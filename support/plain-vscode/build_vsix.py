import json
import os
import tempfile
import zipfile
from pathlib import Path
from xml.sax.saxutils import escape, quoteattr


EXTENSION_DIR = Path(__file__).resolve().parent
PACKAGE_PATH = EXTENSION_DIR / "package.json"

# Fixed ZIP timestamp so identical inputs produce an identical VSIX.
FIXED_TIMESTAMP = (1980, 1, 1, 0, 0, 0)


def add_text(archive, name, contents):
    info = zipfile.ZipInfo(name, FIXED_TIMESTAMP)
    info.compress_type = zipfile.ZIP_DEFLATED
    archive.writestr(info, contents)


def add_file(archive, source_path, archive_name):
    info = zipfile.ZipInfo(archive_name, FIXED_TIMESTAMP)
    info.compress_type = zipfile.ZIP_DEFLATED
    archive.writestr(info, source_path.read_bytes())


def build_manifest(package):
    categories = ", ".join(package.get("categories", []))
    engine = package["engines"]["vscode"]
    return f"""<?xml version="1.0" encoding="utf-8"?>
<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011">
  <Metadata>
    <Identity Language="en-US" Id={quoteattr(package["name"])} Version={quoteattr(package["version"])} Publisher={quoteattr(package["publisher"])} />
    <DisplayName>{escape(package["displayName"])}</DisplayName>
    <Description xml:lang="en-US">{escape(package["description"])}</Description>
    <Categories>{escape(categories)}</Categories>
    <Properties>
      <Property Id="Microsoft.VisualStudio.Code.Engine" Value={quoteattr(engine)} />
    </Properties>
  </Metadata>
  <Installation>
    <InstallationTarget Id="Microsoft.VisualStudio.Code" />
  </Installation>
  <Dependencies />
  <Assets>
    <Asset Type="Microsoft.VisualStudio.Code.Manifest" Path="extension/package.json" />
  </Assets>
</PackageManifest>
"""


def extension_files(package):
    files = [(PACKAGE_PATH, "extension/package.json")]
    grammar_paths = package.get("contributes", {}).get("grammars", [])
    for grammar in grammar_paths:
        relative_path = Path(grammar["path"])
        if relative_path.is_absolute() or ".." in relative_path.parts:
            raise ValueError(f"Invalid extension asset path: {grammar['path']}")
        # The repository root grammar is canonical; the extension-local copy is
        # kept only for editor tooling compatibility.
        source_path = (
            EXTENSION_DIR.parent / "plain.tmLanguage.json"
            if relative_path == Path("syntaxes/plain.tmLanguage.json")
            else EXTENSION_DIR / relative_path
        )
        files.append((source_path, f"extension/{relative_path.as_posix()}"))
    return files


def main():
    with PACKAGE_PATH.open(encoding="utf-8") as package_file:
        package = json.load(package_file)

    output_path = EXTENSION_DIR / f'{package["name"]}-{package["version"]}.vsix'
    with tempfile.TemporaryDirectory(dir=EXTENSION_DIR) as temporary_dir:
        temporary_path = Path(temporary_dir) / output_path.name
        with zipfile.ZipFile(temporary_path, "w", zipfile.ZIP_DEFLATED) as archive:
            add_text(
                archive,
                "[Content_Types].xml",
                """<?xml version="1.0" encoding="utf-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="json" ContentType="application/json" />
  <Default Extension="xml" ContentType="text/xml" />
  <Default Extension="vsixmanifest" ContentType="text/xml" />
</Types>
""",
            )
            add_text(archive, "extension.vsixmanifest", build_manifest(package))
            for source_path, archive_name in extension_files(package):
                if not source_path.is_file():
                    raise FileNotFoundError(f"Extension asset not found: {source_path}")
                add_file(archive, source_path, archive_name)
        os.replace(temporary_path, output_path)

    print(f"Created {output_path}")


if __name__ == "__main__":
    main()
