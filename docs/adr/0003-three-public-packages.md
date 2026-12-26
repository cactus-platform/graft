# Three public packages

Only `graft`, `cambium` and `source` can be imported from other modules. Installing, unpacking and
writing files is useful elsewhere too, but every public package has to stay compatible after 1.0.0,
and a breaking change needs a new module path. A package can become public later; it cannot be taken
back.
