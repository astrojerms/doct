/bin/bash <<'CLEANUP'
set -euo pipefail
root=$(brew --prefix)
cellar=$(brew --cellar)
tap=$(brew --repository local/doct)
for path in "$cellar/doct" "$root/opt/doct" "$root/bin/doct"; do
  [[ ! -e $path && ! -L $path ]] || { echo "Already present: $path"; exit 1; }
done
(
  [[ ! -L $tap && ! -L $tap/Formula && ! -e $tap/.git ]]
  cd "$tap"
  [[ -f .doct-setup && ! -L .doct-setup ]]
  if [[ -e Formula/doct.rb || -L Formula/doct.rb ]]; then
    [[ -f Formula/doct.rb && ! -L Formula/doct.rb ]]
    [[ $(cd Formula && shasum -a 256 doct.rb) == "$(head -n 1 .doct-setup)" ]]
  fi
  {
    head -n 1 .doct-setup
    /usr/bin/find -s . -type f ! -path ./.doct-setup ! -path ./Formula/doct.rb \
      -exec shasum -a 256 {} +
    /usr/bin/find -s . ! -type f -print0
  } | cmp - .doct-setup
)
brew untrust --formula local/doct/doct
brew untap local/doct
echo 'Ready for a fresh install'
CLEANUP
