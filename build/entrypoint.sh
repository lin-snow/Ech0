#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-or-later

set -eu

UID_GID="10001:10001"
DATA_DIR="${ECH0_DATA_PATH:-/app/data}"

if [ "$(id -u)" = "0" ]; then
	if [ -d "${DATA_DIR}" ] && [ "$(stat -c %u "${DATA_DIR}")" != "10001" ]; then
		chown -R "${UID_GID}" "${DATA_DIR}" ||
			echo "ech0: could not take ownership of ${DATA_DIR}" >&2
	fi
	exec su-exec "${UID_GID}" /app/ech0 "$@"
fi

exec /app/ech0 "$@"
