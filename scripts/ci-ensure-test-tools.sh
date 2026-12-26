#!/usr/bin/env bash
# Installs what the Go tests of the `ci` job (.github/workflows/ci.yml) need and the ubuntu-latest image does not ship.
# - ffmpeg / ffprobe: the tests that need them (Judge frame extraction, media, Audio Director mixing, Take / partial
#   regeneration) fail without them in CI (testenv).
# - fonts-noto-cjk: the tests of the telop images (TestCut_Rich*) skip without a Japanese font; it puts one where
#   internal/media/overlay looks for it.
# Only what is missing is installed, via apt (the runner user has passwordless sudo). The Ubuntu mirrors sometimes fail
# to resolve ("Temporary failure resolving 'azure.archive.ubuntu.com'"): apt retries each download itself
# (Acquire::Retries, per-connection timeouts), and the whole update + install is retried a few times with a pause; if
# every attempt fails this ends with an explicit ::error:: (the step's timeout-minutes bounds the total).
set -eu

font=/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc
packages=()
if ! command -v ffmpeg >/dev/null || ! command -v ffprobe >/dev/null; then
  packages+=(ffmpeg)
fi
if [ ! -f "$font" ]; then
  packages+=(fonts-noto-cjk)
fi
if [ "${#packages[@]}" -gt 0 ]; then
  apt_opts=(-o Acquire::Retries=3 -o Acquire::http::Timeout=30 -o Acquire::https::Timeout=30)
  max_attempts=3
  installed=false
  for attempt in $(seq 1 "$max_attempts"); do
    if sudo -n apt-get "${apt_opts[@]}" update &&
      sudo -n apt-get "${apt_opts[@]}" install -y --no-install-recommends "${packages[@]}"; then
      installed=true
      break
    fi
    echo "::warning::Ensure ffmpeg and Japanese fonts (apt): attempt ${attempt}/${max_attempts} failed"
    if [ "$attempt" -lt "$max_attempts" ]; then
      sleep $((attempt * 10))
    fi
  done
  if [ "$installed" != true ]; then
    echo "::error::Ensure ffmpeg and Japanese fonts (apt): apt-get update/install ${packages[*]} failed after ${max_attempts} attempts (see the Ubuntu mirror / DNS errors above)"
    exit 1
  fi
fi
ffmpeg -version | head -1
ffprobe -version | head -1
ls -l "$font"
