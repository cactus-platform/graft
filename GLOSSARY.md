# Graft

Graft keeps versions of a command-line program side by side, and runs the right one.

## Language

**Graft**:
The program that is installed under the name of the tool and stays, whatever version runs.
_Avoid_: launcher, wrapper, shim

**Tool**:
The program whose versions Graft manages, such as the CLI of Cactus.
_Avoid_: CLI (that is one tool), app

**Version**:
A released build of the Tool, named X.Y.Z. Graft has a version too, called the version of Graft.
_Avoid_: release (that is what a Source publishes)

**Source**:
Where Versions come from.
_Avoid_: registry, remote

**Default**:
The Version that runs when nothing else decides.
_Avoid_: current, active, global version

**Pin**:
The Version chosen for one platform. It comes before the Default.
_Avoid_: override, platform version

**Platform**:
An installation of Cactus, known by the URL of its API.
_Avoid_: server, environment

**Platform version**:
The version of Cactus itself on a Platform. It is not the Version of the Tool to use with it.

**Recommended version**:
The Version of the Tool that a Platform asks to be used with it.
_Avoid_: required version, supported version
