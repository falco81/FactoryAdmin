# Working on FactoryAdmin

* Changes are pushed directly to `main`.
* CLI, documentation, comments and changelog are in English. Every text of the web interface is in
  `src/web/static/i18n.js` in English and Czech. Names of buildings and items are in `names.js`.
* Every change of the application gets a new version: raise `VERSION`, describe it in `CHANGELOG.md`,
  run `tools/release.sh` and commit `release/` together with the change. Published versions are never replaced.
* The private release key belongs to the owner and must never get into the repository, a package, a log
  or a commit. Keep it outside the working directory and pass its path in `FACTORYADMIN_RELEASE_KEY`.
* Signatures are checked by online updates only. `./install` and `./install --upgrade` never check
  them, so that a manual upgrade works even after the release key has been replaced.
* Database migrations in `src/store.go` are never edited once released, only added.
* The installer never changes rules of the firewall that are there already, it only adds missing ones after a question.
* No art, fonts, map pictures or other files of the game belong in the repository.
* Tests: `cd src && go vet . && go test .`
