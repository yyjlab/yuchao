"""Classify the existing high-frequency course using the CEFR-J Wordlist 1.6."""

import argparse
from datetime import date
from hashlib import sha256
import io
import json
from pathlib import Path
from urllib.request import urlopen
import xml.etree.ElementTree as ET
from zipfile import ZipFile


ROOT = Path(__file__).resolve().parents[1]
SOURCE_PAGE = "https://www.cefr-j.org/download.html"
ARCHIVE_URL = "https://www.cefr-j.org/data/CEFRJ_wordlist_ver1.6.zip"
LEVELS = {"A1": "starter", "A2": "basic", "B1": "intermediate", "B2": "advanced"}

# The first three groups use original, short examples with Chinese translations.
STARTER_EXAMPLES = {
    "i": (("", "I", " live here."), "我", "我住在这里。"),
    "you": (("Can ", "you", " help me?"), "你", "你能帮我吗？"),
    "go": (("I ", "go", " home at six."), "去、前往", "我六点回家。"),
    "eat": (("I ", "eat", " lunch at noon."), "吃", "我中午吃午饭。"),
    "water": (("I drink ", "water", " every morning."), "水", "我每天早上喝水。"),
    "book": (("I have a ", "book", "."), "书", "我有一本书。"),
    "read": (("I can ", "read", " this book."), "读、阅读", "我能读这本书。"),
    "help": (("I can ", "help", " you."), "帮助", "我可以帮你。"),
    "see": (("I can ", "see", " the door."), "看见", "我看得见那扇门。"),
    "work": (("I can ", "work", " from home."), "工作", "我可以在家工作。"),
    "come": (("Can you ", "come", " today?"), "来", "你今天能来吗？"),
    "play": (("We can ", "play", " after lunch."), "玩", "我们午饭后可以玩。"),
    "home": (("I like to go ", "home", " early."), "家、回家", "我喜欢早点回家。"),
    "friend": (("My ", "friend", " likes this book."), "朋友", "我的朋友喜欢这本书。"),
    "school": (("I like my ", "school", "."), "学校", "我喜欢我的学校。"),
    "room": (("I like this ", "room", "."), "房间", "我喜欢这个房间。"),
    "food": (("I like the ", "food", " here."), "食物", "我喜欢这里的食物。"),
    "family": (("I like to cook with my ", "family", "."), "家人", "我喜欢和家人一起做饭。"),
}


def cefr_levels(archive):
    with ZipFile(io.BytesIO(archive)) as bundle:
        workbook_data = bundle.read("CEFR-J Wordlist Ver1.6.xlsx")
    with ZipFile(io.BytesIO(workbook_data)) as workbook:
        string_table = ET.fromstring(workbook.read("xl/sharedStrings.xml"))
        strings = ["".join(node.text or "" for node in entry.findall(".//{*}t")) for entry in string_table]
        # The ALL sheet contains the headword and CEFR columns for this version.
        rows = ET.fromstring(workbook.read("xl/worksheets/sheet2.xml")).findall(".//{*}row")

    def read_cell(row, column):
        cell = row.find(f"{{*}}c[@r='{column}{row.get('r')}']")
        return strings[int(cell.findtext("{*}v"))] if cell is not None and cell.get("t") == "s" else ""

    if (read_cell(rows[0], "A"), read_cell(rows[0], "C")) != ("headword", "CEFR"):
        raise ValueError("Unexpected CEFR-J wordlist columns")

    levels = {}
    for row in rows[1:]:
        cefr = read_cell(row, "C")
        if cefr in LEVELS:
            for variant in read_cell(row, "A").lower().split("/"):
                word = variant.strip()
                if word:
                    # Teach the earliest attested part of speech first.
                    levels[word] = min(cefr, levels.get(word, cefr))
    return levels


def fallback_level(rank):
    for cefr, last_rank in (("A1", 400), ("A2", 1200), ("B1", 2300)):
        if rank <= last_rank:
            return cefr
    return "B2"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archive", type=Path, help="Use a local copy of the official ZIP archive")
    args = parser.parse_args()
    if args.archive:
        archive = args.archive.read_bytes()
    else:
        with urlopen(ARCHIVE_URL, timeout=30) as response:
            archive = response.read()

    course = json.loads((ROOT / "src/frequency-course.json").read_text(encoding="utf-8"))
    words = [item[0] for item in course["items"]]
    if len(words) != 3500 or len(set(words)) != 3500 or STARTER_EXAMPLES.keys() - set(words):
        raise ValueError("Expected 3500 distinct words including all authored starter examples")

    graded = cefr_levels(archive)
    bands = {name: [] for name in LEVELS.values()}
    bands["starter"].extend(STARTER_EXAMPLES)
    for rank, word in enumerate(words, start=1):
        if word not in STARTER_EXAMPLES:
            cefr = graded.get(word) or fallback_level(rank)
            bands[LEVELS[cefr]].append(word)

    source = {
        "title": "The CEFR-J Wordlist Version 1.6",
        "compiler": "Yukio Tono, Tokyo University of Foreign Studies",
        "url": SOURCE_PAGE,
        "archive": ARCHIVE_URL,
        "retrieved": date.today().isoformat(),
        "sha256": sha256(archive).hexdigest(),
        "method": "Earliest listed level, then course frequency rank within each level. Unlisted words use frequency bands and the first 18 examples are original.",
        "unlisted": sum(word not in graded for word in words),
    }
    examples = {word: {"parts": parts, "meaning": meaning, "translation": translation}
                for word, (parts, meaning, translation) in STARTER_EXAMPLES.items()}
    output = ROOT / "src/frequency-levels.json"
    output.write_text(json.dumps({"source": source, "bands": bands, "examples": examples},
                                 ensure_ascii=False, indent=2) + "\n", encoding="utf-8", newline="\n")
    print(", ".join(f"{name}: {len(words)}" for name, words in bands.items()))
    print(f"Estimated by frequency: {source['unlisted']}")


if __name__ == "__main__":
    main()
