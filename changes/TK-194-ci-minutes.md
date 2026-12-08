### Details

- CI (TK-194): a push to main runs no checks, a push to release/* runs only lint and test, web and web-sizes start only when the web can change, web sizes walk chromium at every width in one job (no webkit), and the release build is one arm64 job with a cached cross build.
