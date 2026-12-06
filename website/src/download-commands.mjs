// The commands the download page shows (src/pages/download.astro and
// vi/download.astro), in both languages. Each line is written out here as
// shown, with <version> for the version: check-site-installs.mjs holds every
// line of code a page shows to a line of the sources, and
// server/release_sign_test.go holds the key lines to the one install.sh pins.

const block = (s) => s.trim();

export const INSTALL_DEB = block(String.raw`
sudo apt install ./termote-desktop-<version>-linux-amd64.deb
`);

export const INSTALL_RPM = block(String.raw`
sudo dnf install ./termote-desktop-<version>-linux-amd64.rpm
`);

// The AppImage brings no libraries: GTK 4 and WebKitGTK 6.0 first
export const APPIMAGE_DEB = block(String.raw`
sudo apt install libgtk-4-1 libwebkitgtk-6.0-4
chmod +x termote-desktop-<version>-linux-amd64.AppImage
./termote-desktop-<version>-linux-amd64.AppImage
`);

export const APPIMAGE_RPM = block(String.raw`
sudo dnf install gtk4 webkitgtk6.0
chmod +x termote-desktop-<version>-linux-amd64.AppImage
./termote-desktop-<version>-linux-amd64.AppImage
`);

// The file's own .sha256, in the folder both were downloaded to
export const SHA256_LINUX = block(String.raw`
sha256sum -c termote-desktop-<version>-linux-amd64.deb.sha256
`);

export const SHA256_MACOS = block(String.raw`
shasum -a 256 -c termote-desktop-<version>-darwin-arm64.dmg.sha256
`);

export const SHA256_WINDOWS = block(String.raw`
(Get-FileHash termote-desktop-<version>-windows-amd64-setup.exe -Algorithm SHA256).Hash.ToLower()
Get-Content termote-desktop-<version>-windows-amd64-setup.exe.sha256
`);

// The release's checksums.txt, signed with the release key: its SSHSIG
// signature with ssh-keygen (OpenSSH 8.1 or later), then the file's line
export const SIGNED_LINUX = block(String.raw`
echo 'termote-release ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDq+5Oa2sxWyj1xx7qUaqQt7tUFCdVOhEiYITPbrPT2g' > allowed_signers
ssh-keygen -Y verify -f allowed_signers -I termote-release -n termote-release -s checksums.txt.sshsig < checksums.txt
grep ' termote-desktop-<version>-linux-amd64.deb$' checksums.txt | sha256sum -c
`);

export const SIGNED_MACOS = block(String.raw`
echo 'termote-release ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDq+5Oa2sxWyj1xx7qUaqQt7tUFCdVOhEiYITPbrPT2g' > allowed_signers
ssh-keygen -Y verify -f allowed_signers -I termote-release -n termote-release -s checksums.txt.sshsig < checksums.txt
grep ' termote-desktop-<version>-darwin-arm64.dmg$' checksums.txt | shasum -a 256 -c
`);

export const SIGNED_WINDOWS = block(String.raw`
Set-Content allowed_signers 'termote-release ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDq+5Oa2sxWyj1xx7qUaqQt7tUFCdVOhEiYITPbrPT2g'
cmd /c "ssh-keygen -Y verify -f allowed_signers -I termote-release -n termote-release -s checksums.txt.sshsig < checksums.txt"
Select-String termote-desktop-<version>-windows-amd64-setup.exe checksums.txt
(Get-FileHash termote-desktop-<version>-windows-amd64-setup.exe -Algorithm SHA256).Hash.ToLower()
`);

// The same check with OpenSSL 3 and the key as PEM (checksums.txt.sig)
export const SIGNED_OPENSSL = block(String.raw`
printf '%s\n' '-----BEGIN PUBLIC KEY-----' 'MCowBQYDK2VwAyEAOr7k5razFbKPXHHupRqpC3u1QUJ1U6ESJghM9us9PaA=' '-----END PUBLIC KEY-----' > release-key.pem
openssl pkeyutl -verify -pubin -inkey release-key.pem -rawin -in checksums.txt -sigfile checksums.txt.sig
`);
