# Application configuration

Most commands read native HCL from the user configuration directory under
`within.website/x/<program>.hcl`. On Linux the default directory is
`~/.config`. Use `-config /path/to/file.hcl` to override it. A missing
default file is optional. An invalid file or a missing explicit path stops startup.

Use the flag names from `-help` without the leading dash. For example, relayd accepts

```hcl
bind         = ":3004"
proxy-to     = "http://localhost:5000"
use-autocert = false
```

Quote durations and custom values. For a flag with a dot in its name, use
`flags = { "log.level" = "info" }`. The startup options config, license and
manpage are reserved. The adapter applies to the registered Go flag set.
Subcommands with independent flag sets can call `flaghcl.ParseFile(path, fs)`.

The highest priority setting wins.

1. Explicit command line flags
2. HCL attributes
3. Mounted secrets under /run/secrets
4. Process environment variables
5. Environment defaults in .env.hcl in the working directory
6. Compiled defaults

## Upgrading

When the HCL file is missing, startup converts the old file once. Both files
can contain credentials. Keep both private and out of version control.
The new file has mode 0600. Read-only mounts use an in-memory conversion on
each start. Update the source of a managed mount to make the change permanent.

| Legacy file                               | Destination      |
| ----------------------------------------- | ---------------- |
| PROGRAM.config                            | PROGRAM.hcl      |
| .env                                      | .env.hcl         |
| Guest environment NAME.env for orodyagzou | NAME.hcl         |
| ai-providers.json                         | ai-providers.hcl |
| config.ts for within.website              | config.hcl       |
| IAM or Sakurajima NAME.json               | NAME.hcl         |

Run `x config migrate FILE` to convert confyg or dotenv separately.
The standalone command preserves confyg values as strings. Start the target
program to check its flag names and types. For structured files, use the
owning application. Sakurajima -check validates without writing the conversion.
A TySON import evaluates the trusted source once and freezes the resulting
repository list. Use -repos-config or REPOS_CONFIG to select its HCL file.

Environment files use a string map.

```hcl
environment = {
  WORKER_COUNT = "4"
}
```

AI providers use ordered blocks.

```hcl
provider "local" {
  api_key  = "example"
  base_url = "http://localhost:11434/v1"
}
```

The systemd packages for httpdebug, relayd and ingressd ship HCL files.
Their old EnvironmentFile entries are optional during the transition.
Move existing overrides into the packaged HCL file before removing the old file.

For rollback, restore the prior binary and its original config path. Carry
over any changes made in HCL since migration. Legacy startup readers are
scheduled for removal after two release cycles.
