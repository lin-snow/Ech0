// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

declare namespace App {
  namespace Api {
    namespace Init {
      type Status = {
        initialized: boolean
        owner_exists: boolean
      }

      type InitOwnerParams = {
        username: string
        password: string
        email?: string
        locale?: string
        site_title?: string
      }
    }

    namespace Connect {
      type Connect = {
        server_name: string
        server_url: string
        logo: string
        total_echos: number
        today_echos: number
        sys_username: string
        version: string
        protocol?: string
        endpoint_id?: string
        description?: string
        locale?: string
      }

      type Connected = {
        id: string
        connect_url: string
        protocol?: string
        endpoint_id?: string
        status?: string
        last_error?: string
        last_probe_at?: number
      }

      type ConnectedHealth = {
        id: string
        connect_url: string
        status: 'online' | 'offline'
        version: string
        protocol?: string
        endpoint_id?: string
      }
    }
  }
}
