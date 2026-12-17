# Security Policy

## Supported versions

Ech0 is distributed as a self-hosted binary and container image. Only the
newest release receives security fixes; there are no maintained LTS branches.

## Reporting a vulnerability

Do not open a public issue.

Use GitHub's private vulnerability reporting:

https://github.com/lin-snow/Ech0/security/advisories/new

Include the affected version (from `GET /api/v1/instance` or the About tab),
the deployment method, and reproduction steps. Expect an acknowledgement
within 72 hours, and an advisory published alongside the fix.

## Scope

In scope: authentication and authorization, credential and session handling,
file upload and storage, SSRF and egress controls, SQL injection, template
injection, and container breakout.

Out of scope: findings that require an already-compromised host, missing
security headers with no demonstrated impact, and scanner output without a
reproduction.
