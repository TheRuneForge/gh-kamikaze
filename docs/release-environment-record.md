# Release environment record

Every CI run uploads an `environment-record` artifact containing the runner image, operating system, tool versions, Git commit and installed Debian package inventory. The release workflow attaches the same `release-environment.txt` record to each published GitHub Release. See [Release and build records](https://github.com/TheRuneForge/gh-kamikaze/blob/main/docs/RELEASES.md) for the contents and retention details.
