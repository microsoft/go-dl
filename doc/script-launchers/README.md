# Shortcut launchers for vendored scripts

[msgo.sh](./msgo.sh) and [msgo.ps1](./msgo.ps1) are example launchers for the vendored `latest/msgo` scripts.
Follow the [vendoring instructions](../../README.md#install-without-go), then copy either launcher or both in the folder that contains your `vendor` directory.
The launchers locate `vendor` relative to themselves and pass through arguments and exit status.

If you vendor a different wrapper, such as `latest/msgo-previous`, update the path in the launcher to point to that wrapper's vendored script.

```sh
sh ./msgo.sh download
sh ./msgo.sh version
```

```powershell
pwsh ./msgo.ps1 download
pwsh ./msgo.ps1 version
```
