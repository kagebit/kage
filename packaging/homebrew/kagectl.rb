# Homebrew formula, written by hand and NOT published.
# Every URL and sha256 below is a PLACEHOLDER until a real release exists: take them from
# that release's checksums.txt. darwin builds are compiled but untested.
class Kagectl < Formula
  desc "Finds the Docker ports your firewall thinks it is blocking"
  homepage "https://PLACEHOLDER.invalid/kage"
  version "PLACEHOLDER"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "https://PLACEHOLDER.invalid/kage/releases/download/vPLACEHOLDER/kagectl_PLACEHOLDER_darwin_arm64.tar.gz"
      sha256 "PLACEHOLDER"
    end
    on_intel do
      url "https://PLACEHOLDER.invalid/kage/releases/download/vPLACEHOLDER/kagectl_PLACEHOLDER_darwin_amd64.tar.gz"
      sha256 "PLACEHOLDER"
    end
  end

  on_linux do
    on_arm do
      url "https://PLACEHOLDER.invalid/kage/releases/download/vPLACEHOLDER/kagectl_PLACEHOLDER_linux_arm64.tar.gz"
      sha256 "PLACEHOLDER"
    end
    on_intel do
      url "https://PLACEHOLDER.invalid/kage/releases/download/vPLACEHOLDER/kagectl_PLACEHOLDER_linux_amd64.tar.gz"
      sha256 "PLACEHOLDER"
    end
  end

  def install
    bin.install "kagectl"
  end

  test do
    assert_match "kagectl", shell_output("#{bin}/kagectl version")
  end
end
