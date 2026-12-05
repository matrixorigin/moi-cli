# Temporary Astra Windows patch probe

This branch provides an isolated GitHub-hosted Windows validation lane for the
local Astra feature branch. It does not publish Astra or moi-cli releases and
does not change the production update channel.

- Astra repository: `matrixorigin/Astra`
- Fixed baseline: `69c3296f685f877772e9fad579dc39ccaa78a546`
- Patched head: `cc37c9b680097164d32470dfaa8b08309a7cd8dc`
- Expected patched tree: `4912012b247709ee9fee8f3f3e94cbfabeaca9d2`

The workflow checks out the fixed baseline, applies `astra-windows.patch`, and
compares the resulting Git tree with the expected patched tree before building.
It then builds `astra.exe` and `astra-edge.exe`, compiles the relevant Windows
test targets, runs platform-specific tests, and performs native startup probes.

This lane exists because branch creation in the Astra repository is currently
restricted. It is validation infrastructure only; the canonical changes remain
in the Astra feature branch.
