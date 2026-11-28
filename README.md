# Blockit

[![Build](https://github.com/gomicro/blockit/actions/workflows/build.yml/badge.svg?branch=main)](https://github.com/gomicro/blockit/actions/workflows/build.yml?query=branch%3Amain)
[![Go Reference](https://pkg.go.dev/badge/github.com/gomicro/blockit.svg)](https://pkg.go.dev/github.com/gomicro/blockit)
[![Release](https://img.shields.io/github/v/release/gomicro/blockit)](https://github.com/gomicro/blockit/releases/latest)
[![License](https://img.shields.io/github/license/gomicro/blockit)](LICENSE.md)

Blockit helps Go services coordinate readiness with their dependencies.

## Primary Use Case

A service can configure itself and expose a status endpoint before its database,
telemetry, or logging infrastructure is ready. Blockit lets the service wait for
those dependencies before reporting readiness. This is especially useful in
containerized environments where services start asynchronously.

## Usage

See the API documentation for examples: [GoDoc](https://pkg.go.dev/github.com/gomicro/blockit)
