"""Check the merged app, including components contributed by transitive plugins."""
import sys
from xml.etree import ElementTree

NAME = "{http://schemas.android.com/apk/res/android}name"
ALLOWED_STARTUP = {
    "application": {"android.app.Application"},
    "provider": {
        "com.crazecoder.openfile.FileProvider",
        "androidx.startup.InitializationProvider",
    },
    "receiver": {"androidx.profileinstaller.ProfileInstallReceiver"},
    "service": set(),
    "meta-data": {
        "androidx.emoji2.text.EmojiCompatInitializer",
        "androidx.lifecycle.ProcessLifecycleInitializer",
        "androidx.profileinstaller.ProfileInstallerInitializer",
        "android.support.FILE_PROVIDER_PATHS",
    },
}


def audit(manifest):
    app = manifest.find("application")
    if app is None or manifest.find("uses-sdk") is None:
        raise ValueError("Supply the merged Android manifest")
    for component in [app, *app.findall("provider"), *app.findall("receiver"),
                      *app.findall("service"), *app.findall("provider/meta-data")]:
        name = component.get(NAME)
        if name not in ALLOWED_STARTUP[component.tag]:
            raise ValueError(f"Review pre-consent Android startup component {name}")


if __name__ == "__main__":
    document = ElementTree.parse(sys.argv[1]).getroot()
    audit(document)
    ElementTree.SubElement(document.find("application"), "provider", {NAME: "example.PushInitializer"})
    try:
        audit(document)
    except ValueError:
        print("Merged manifest passed. A synthetic push initializer was rejected.")
    else:
        raise AssertionError("Pre-consent push initialization was not rejected")
