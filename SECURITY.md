# Security policy

## Threat model

`elang-explorer` parses untrusted `.e` / `.ec` files. The parser:

- only **reads bytes**; it never executes, loads, compiles or unpacks code from a project;
- makes **no network requests**, calls no external programs and links no 易语言 components;
- performs bounds checks on every read, limits recursion depth (2048) and turns panics into
  parse errors, so a truncated or malicious file cannot crash the process.

The tool does not download or ship any 易语言 `exe`/`dll`/`fne`/`fnr`/`ec` binaries. The only
sample in the repository (`testdata/dns.e`) is pure data used by the tests.

Note that this is a static **reader**: it cannot determine whether an `.e` file is malicious.
If you inspect untrusted projects, use an isolated environment and do not open them with the
易语言 IDE.

## Reporting a vulnerability

Please **do not** open a public issue for security problems. Instead, use GitHub's
[private vulnerability reporting](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities)
on this repository, or contact the maintainer through the profile at
<https://github.com/AliceSync>.

Include the affected version/commit, a minimal reproducer (a crafted `.e` or the byte offset
and structure that triggers the issue) and the observed impact. We aim to acknowledge reports
within a few days.

## Supported versions

Only the current `main` branch is supported with security fixes.
