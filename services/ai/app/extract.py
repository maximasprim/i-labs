"""Plain text from a document a visitor attached. The file is untrusted: sizes are bounded and nothing is executed."""
import io
import zipfile
from xml.etree import ElementTree

from pypdf import PdfReader

MAX_CHARS = 50_000
MAX_PAGES = 50


def extract_text(filename: str, data: bytes) -> str:
    name = filename.lower()
    if name.endswith(".pdf"):
        pages = PdfReader(io.BytesIO(data)).pages
        text = "\n".join((p.extract_text() or "") for p in list(pages)[:MAX_PAGES])
    elif name.endswith(".docx"):
        with zipfile.ZipFile(io.BytesIO(data)) as z:
            if z.getinfo("word/document.xml").file_size > 10_000_000:
                raise ValueError("too large")
            xml = z.read("word/document.xml")
        if b"<!DOCTYPE" in xml:
            raise ValueError("unsupported document")
        ns = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"
        text = "\n".join("".join(t.text or "" for t in p.iter(f"{ns}t")) for p in ElementTree.fromstring(xml).iter(f"{ns}p"))
    elif name.endswith(".txt"):
        text = data.decode("utf-8", "replace")
    else:
        raise ValueError("unsupported type")
    return text.strip()[:MAX_CHARS]
