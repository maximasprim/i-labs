import io
import zipfile

import pytest

from app.extract import extract_text

W = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"


def docx(xml: str) -> bytes:
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w") as z:
        z.writestr("word/document.xml", xml)
    return buf.getvalue()


def test_reads_docx_and_text():
    xml = f'<w:document xmlns:w="{W}"><w:body><w:p><w:r><w:t>Hello</w:t></w:r></w:p><w:p><w:r><w:t>World</w:t></w:r></w:p></w:body></w:document>'
    assert extract_text("a.docx", docx(xml)) == "Hello\nWorld"
    assert extract_text("a.txt", b" hi ") == "hi"


@pytest.mark.parametrize("name,data", [("a.png", b"x"), ("a.pdf", b"not a pdf"), ("a.docx", docx("<!DOCTYPE x><x/>"))])
def test_refuses_what_it_cannot_read(name, data):
    with pytest.raises(Exception):
        extract_text(name, data)
