# Release notes in the panel

**Why:** an admin should know what a release changes, in the core and in each
module, before pressing Update.

**Goals**

- Settings → Updates shows the changes, grouped by Core and module name, before
  the Update button.
- An admin who skipped releases sees the notes of every release they missed.
- A "What's new" link shows the notes of the installed release afterwards.

**Not doing:** publishing modules separately, notes on the Module Store page,
translating the notes, notes for releases before 1.6.1.

**Constraints**

- One hand-written `CHANGELOG.md` in the repository root: short plain English
  for the admin, not commit messages.
- The panel reads the newer release's copy from GitHub, since the running
  install doesn't have it yet.
- Missing notes or no GitHub never block or change the Update button.

**Approaches**

1. One `CHANGELOG.md` (chosen): one file, written along with the code.
2. GitHub release notes: written on the website; a tag without a release shows
   nothing.
3. A changelog inside each module: many files to keep up to date.

**Left to the builder:** the file's exact heading format, the API shape, caching.
