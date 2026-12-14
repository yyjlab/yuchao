"""Generate US English MP3 clips with espeakng-loader 0.2.4 and lameenc 1.9.0.

Pass --quests to build the listening clues for English Quests.
"""

import argparse
import ctypes
import json
import os
from pathlib import Path
from tempfile import TemporaryDirectory

import espeakng_loader
import lameenc


ROOT = Path(__file__).resolve().parents[1]
GROUP_SIZE = 80
AUDIO_OUTPUT_SYNCHRONOUS = 2
POSITION_CHARACTER = 1
CHARS_UTF8 = 1
PARAMETER_RATE = 1
SYNTH_CALLBACK = ctypes.CFUNCTYPE(ctypes.c_int, ctypes.POINTER(ctypes.c_short), ctypes.c_int, ctypes.c_void_p)


def open_voice():
    library_path = Path(espeakng_loader.get_library_path())
    if os.name == "nt":
        with os.add_dll_directory(str(library_path.parent)):
            voice = ctypes.CDLL(str(library_path))
    else:
        voice = ctypes.CDLL(str(library_path))
    voice.espeak_Initialize.argtypes = [ctypes.c_int, ctypes.c_int, ctypes.c_char_p, ctypes.c_int]
    voice.espeak_SetVoiceByName.argtypes = [ctypes.c_char_p]
    voice.espeak_SetSynthCallback.argtypes = [SYNTH_CALLBACK]
    voice.espeak_Synth.argtypes = [ctypes.c_char_p, ctypes.c_size_t, ctypes.c_uint, ctypes.c_int,
                                 ctypes.c_uint, ctypes.c_uint, ctypes.c_void_p, ctypes.c_void_p]
    data_root = os.fsencode(Path(espeakng_loader.get_data_path()).parent)
    sample_rate = voice.espeak_Initialize(AUDIO_OUTPUT_SYNCHRONOUS, 0, data_root, 0)
    if sample_rate <= 0 or voice.espeak_SetVoiceByName(b"en-us"):
        raise RuntimeError("eSpeak NG US English voice could not be initialized")
    if voice.espeak_SetParameter(PARAMETER_RATE, 145, 0):
        raise RuntimeError("Could not set the speech rate")
    return voice, sample_rate


def new_encoder(sample_rate, bit_rate=24):
    encoder = lameenc.Encoder()
    encoder.set_bit_rate(bit_rate)
    encoder.set_in_sample_rate(sample_rate)
    encoder.set_channels(1)
    encoder.set_quality(3)
    return encoder


def build_frequency_audio(synthesize, sample_rate, padding, staging):
    course = json.loads((ROOT / "src/frequency-course.json").read_text(encoding="utf-8"))
    words = [item[0] for item in course["items"]]
    if not words or len(set(words)) != len(words):
        raise ValueError("The course must contain distinct words")
    output = staging / "frequency-audio"
    output.mkdir()
    clips = {}
    for offset in range(0, len(words), GROUP_SIZE):
        group = offset // GROUP_SIZE
        encoder = new_encoder(sample_rate)
        position = 0
        audio = bytearray()
        for word in words[offset:offset + GROUP_SIZE]:
            frames = padding + synthesize("I" if word == "i" else word) + padding
            next_position = position + len(frames) // 2
            start = round(position * 1000 / sample_rate)
            duration = round(next_position * 1000 / sample_rate) - start
            clips[word] = [group, start, duration]
            audio.extend(encoder.encode(frames))
            position = next_position
        audio.extend(encoder.flush())
        (output / f"{group}.mp3").write_bytes(audio)
    source = {"engine": "eSpeak NG via espeakng-loader 0.2.4", "voice": "en-us",
              "url": "https://github.com/espeak-ng/espeak-ng"}
    index = {"source": source, "clips": clips}
    (staging / "frequency-audio.json").write_text(json.dumps(index, separators=(",", ":")) + "\n", encoding="utf-8")
    print(f"Generated {len(clips)} clips in {group + 1} files.")


def build_quest_audio(synthesize, sample_rate, padding, staging):
    quests = json.loads((ROOT / "src/english-quests.json").read_text(encoding="utf-8"))
    output = staging / "quest-audio"
    output.mkdir()
    for quest in quests:
        for index, task in enumerate(quest["tasks"], start=1):
            encoder = new_encoder(sample_rate, 40)
            audio = encoder.encode(padding + synthesize(task["line"]) + padding)
            audio.extend(encoder.flush())
            (output / f"{quest['id']}-{index}.mp3").write_bytes(audio)
    print(f"Generated {sum(len(quest['tasks']) for quest in quests)} listening clues.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--quests", action="store_true")
    args = parser.parse_args()
    voice, sample_rate = open_voice()
    padding = bytes(round(sample_rate * 0.08) * 2)
    pcm = bytearray()

    @SYNTH_CALLBACK
    def collect(samples, count, _events):
        if samples and count:
            pcm.extend(ctypes.string_at(samples, count * 2))
        return 0

    def synthesize(text):
        pcm.clear()
        value = text.encode("utf-8")
        if voice.espeak_Synth(value, len(value) + 1, 0, POSITION_CHARACTER, 0, CHARS_UTF8, None, None) or not pcm:
            raise RuntimeError(f"No synthesized audio for {text}")
        return pcm

    voice.espeak_SetSynthCallback(collect)
    try:
        build = build_quest_audio if args.quests else build_frequency_audio
        src = ROOT / "src"
        with TemporaryDirectory(prefix=".audio-", dir=src) as temp:
            staging = Path(temp)
            build(synthesize, sample_rate, padding, staging)
            for asset in sorted(staging.glob("*/*.mp3")):
                target = src / asset.relative_to(staging)
                target.parent.mkdir(exist_ok=True)
                asset.replace(target)
            index = staging / "frequency-audio.json"
            if index.exists():
                index.replace(src / index.name)
    finally:
        voice.espeak_Terminate()


if __name__ == "__main__":
    main()
