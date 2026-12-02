"""Build the 3,500-word course from the bundled ECDICT revision and Tatoeba CC0."""

import bz2
import csv
from hashlib import sha256
import io
import json
from pathlib import Path
import re
from urllib.request import urlopen


ROOT = Path(__file__).resolve().parents[1]
SIZE = 3500
TOKEN = re.compile(r"[A-Za-z]+(?:['-][A-Za-z]+)*")
TATOEBA = "https://downloads.tatoeba.org/exports/per_language/eng/eng_sentences_CC0.tsv.bz2"
# Keep the course focused on everyday usage and suitable for independent study.
SENSITIVE = set("arse asshole bastard bitch bloody bullshit cock cunt damn dick fuck fucking "
                "murder murdered rape rapist sex sexual shit suicide terrorist torture".split())
SENTENCE = re.compile(r"[A-Z][A-Za-z ,;:'-]*[.!?]")
# ECDICT lists only some conjugations for be.
EXTRA_FORMS = {"be": {"am", "are", "were"}}


def ranked_words(dictionary):
    revision = dictionary["source"].rsplit("/", 1)[-1]
    if not re.fullmatch(r"[0-9a-f]{40}", revision):
        raise ValueError("The bundled dictionary needs an ECDICT commit ID")
    source = f"https://raw.githubusercontent.com/skywind3000/ECDICT/{revision}/ecdict.csv"
    entries = dictionary["entries"]
    ranks = {}
    inflections = {}
    with urlopen(source, timeout=45) as response:
        reader = csv.DictReader(io.TextIOWrapper(response, encoding="utf-8-sig", newline=""))
        for row in reader:
            raw = row["word"].strip()
            word = raw.lower()
            if (raw != word and raw != "I") or not TOKEN.fullmatch(raw):
                continue
            if word not in entries or not entries[word][0] or word in SENSITIVE:
                continue
            coca, bnc = (int(row[key]) if row[key].isdigit() else 0 for key in ("frq", "bnc"))
            if coca or bnc:
                rank = (coca == 0, coca or bnc, bnc or 10**9)
                if word not in ranks or rank < ranks[word]:
                    ranks[word] = rank
                    forms = set(EXTRA_FORMS.get(word, ()))
                    for field in row["exchange"].lower().split("/"):
                        kind, _, form = field.partition(":")
                        if kind in {"p", "d", "i", "3", "r", "t", "s"} and form != word and TOKEN.fullmatch(form):
                            forms.add(form)
                    inflections[word] = sorted(forms)
    words = sorted(ranks, key=lambda word: (*ranks[word], word))[:SIZE]
    if len(words) != SIZE:
        raise ValueError(f"Expected {SIZE} eligible words, got {len(words)}")
    return words, inflections


def source_sentences(words, inflections):
    with urlopen(TATOEBA, timeout=45) as response:
        archive = response.read()
        modified = response.headers.get("Last-Modified")
    candidates = {word: [] for word in words}
    targets = {}
    for word in words:
        for form in [word, *inflections[word]]:
            targets.setdefault(form, []).append(word)
    for line in bz2.decompress(archive).decode("utf-8-sig").splitlines():
        fields = line.split("\t")
        if len(fields) < 3 or fields[1] != "eng":
            continue
        sentence_id, _, sentence = fields[:3]
        sentence = sentence.replace("’", "'").strip()
        if not SENTENCE.fullmatch(sentence) or not sentence_id.isdigit():
            continue
        tokens = list(TOKEN.finditer(sentence))
        if not 4 <= len(tokens) <= 16:
            continue
        lowered = [token.group().lower() for token in tokens]
        if SENSITIVE.intersection(lowered):
            continue
        # Prefer concise examples with ordinary punctuation and the word in context.
        score = (abs(len(tokens) - 8), sentence.count(",") + sentence.count(";"), len(sentence))
        for index, token in enumerate(tokens):
            form = lowered[index]
            if lowered.count(form) != 1 or (index and form != "i" and token.group()[0].isupper()):
                continue
            for word in targets.get(form, []):
                if sum(part in {word, *inflections[word]} for part in lowered) != 1:
                    continue
                choices = candidates[word]
                choices.append(((form != word, *score), int(sentence_id), sentence, token.start(), token.end()))
                if len(choices) > 8:
                    choices.sort()
                    choices.pop()
    used = set()
    examples = {}
    # Reserve scarce examples first and reuse a sentence only if needed for coverage.
    for word in sorted(words, key=lambda entry: (len(candidates[entry]), entry)):
        choices = sorted(candidates[word])
        if choices:
            _, source_id, sentence, start, end = next((item for item in choices if item[1] not in used), choices[0])
            used.add(source_id)
            examples[word] = [sentence[:start], sentence[start:end], sentence[end:], source_id]
    return examples, {"url": TATOEBA, "license": "CC0-1.0", "lastModified": modified, "sha256": sha256(archive).hexdigest()}


def main():
    dictionary = json.loads((ROOT / "src/word-dictionary.json").read_text(encoding="utf-8"))
    words, inflections = ranked_words(dictionary)
    examples, source = source_sentences(words, inflections)
    output = ROOT / "src/frequency-course.json"
    metadata = {"frequency": dictionary["source"], "ranking": "ECDICT COCA ranks, then BNC ranks", "sentences": source}
    items = [json.dumps([word, examples.get(word), *([inflections[word]] if inflections[word] else [])],
                        ensure_ascii=False, separators=(",", ":")) for word in words]
    body = '{"source":' + json.dumps(metadata, ensure_ascii=False) + ',\n"items":[\n'
    output.write_text(body + ",\n".join(items) + "\n]}\n", encoding="utf-8", newline="\n")
    print(f"{len(words)} words, {len(examples)} contextual blanks, {len(words) - len(examples)} composition-only cards.")
    print(f"Tatoeba export {source['lastModified']}, {output.stat().st_size} bytes.")


if __name__ == "__main__":
    main()
