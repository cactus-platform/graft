# Choices have a file of their own

The Default and the Pins are in `graft.json`, beside the `config.json` of the CLI. One file would be
simpler, but the CLI 1.0.0 rewrites `config.json` without the fields it does not know, so the first
`cactus login` with it would erase them.
