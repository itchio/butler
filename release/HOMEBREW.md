# Homebrew tap

Tagged releases are published to the Homebrew tap
[`itchio/homebrew-tap`](https://github.com/itchio/homebrew-tap) so users can run:

```sh
brew install itchio/tap/butler
```

The formula installs the prebuilt, signed and notarized zips from the GitHub
release (`butler-darwin-universal.zip`, `butler-linux-amd64.zip`,
`butler-linux-arm64.zip`). Nothing is compiled by Homebrew.

## How it works

The last step of the `deploy` job in `.github/workflows/build-release.yml`
runs `release/update-tap.sh <tag> .` after the zips are uploaded to the GitHub
release. The script renders `release/homebrew/butler.rb.tmpl` with the new
version and sha256 sums, and pushes `Formula/butler.rb` to the tap.

The step does nothing when the `TAP_TOKEN` secret is unset, or when the deploy
did not include all of darwin-universal, linux-amd64 and linux-arm64.

## One-time setup

1. Create a public, empty repository named `homebrew-tap` in the `itchio`
   organization. The `homebrew-` prefix is required for `brew tap itchio/tap`
   to resolve it.
2. Create a fine-grained personal access token (or a GitHub App token) limited
   to that repository, with **Contents: read and write**.
3. Add it as a secret named `TAP_TOKEN` on the `production` environment of
   `itchio/butler` (Settings > Environments > production), the environment the
   `deploy` job runs in.
4. Cut the next release as usual. The tap gets its first commit
   (`Formula/butler.rb`) from the workflow.

To populate the tap for an already-published release without waiting, from a
butler checkout:

```sh
mkdir zips && cd zips
for z in darwin-universal linux-amd64 linux-arm64; do
  curl -fsSLO "https://github.com/itchio/butler/releases/download/v15.32.0/butler-$z.zip"
done
cd ..

git clone git@github.com:itchio/homebrew-tap.git ../homebrew-tap
mkdir -p ../homebrew-tap/Formula
DRY_RUN=1 release/update-tap.sh v15.32.0 ./zips > ../homebrew-tap/Formula/butler.rb
cd ../homebrew-tap && git add Formula/butler.rb && git commit -m "butler 15.32.0" && git push
```

## Testing the formula

Homebrew only installs formulae that live in a tap, so use a throwaway local one:

```sh
DRY_RUN=1 release/update-tap.sh v15.32.0 ./zips > butler.rb
brew tap-new --no-git local/buttertest
cp butler.rb "$(brew --repository)/Library/Taps/local/homebrew-buttertest/Formula/"
brew install local/buttertest/butler
brew test local/buttertest/butler
brew audit --strict --new local/buttertest/butler

# clean up
brew uninstall butler && brew untap local/buttertest
```

## Rotating or revoking

Replace the `TAP_TOKEN` secret. Users are unaffected; only automatic updates
stop until the new token is in place.
