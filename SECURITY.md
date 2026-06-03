# Security Policy

## Reporting a vulnerability

Please report security issues privately to **security@mcploom.dev**. Do not open
public issues for vulnerabilities.

Include where possible:

- A description of the issue and its impact.
- Steps to reproduce (a minimal proof of concept if you have one).
- Affected version/commit and configuration.

We aim to acknowledge reports within 3 business days and to provide a remediation
timeline after triage. Please give us a reasonable window to ship a fix before
any public disclosure.

## Scope

MCPLoom's threat model and built-in protections (multi-tenant isolation, secret
encryption, SSRF guard, rate limiting, per-endpoint MCP auth, RBAC) are
documented in [docs/security-model.md](docs/security-model.md).

## Supported versions

This project is pre-1.0; security fixes target the `main` branch. Pin to a
commit and watch releases until a stable line is published.
