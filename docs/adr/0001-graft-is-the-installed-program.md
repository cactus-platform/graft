# Graft is the installed program

Graft is installed as `cactus` and runs a Version of the CLI for every command, as rustup does. The
CLI could have updated itself instead, but then switching back to a Version without that feature,
such as 1.0.0, would lose the way forward. The cost is that Graft must know which options choose the
Platform, and must stay out of the way of all others.
