// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  CONNECT_PROTOCOL_LEGACY,
  CONNECT_PROTOCOL_V1,
  fetchPeerEchoesPage,
  fetchPeerProfile,
  mapV1EchoToHubEcho,
  sanitizePeerLogoUrl,
} from '@/utils/connectPeer'

function mockResponse(status: number, body: string): Response {
  return new Response(body, { status })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('connectPeer (direct browser dual-protocol client)', () => {
  it('loads ech0-connect/1 profile directly with credentials omitted', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      mockResponse(
        200,
        JSON.stringify({
          protocol: CONNECT_PROTOCOL_V1,
          endpointId: 'ep_1',
          url: 'https://pro.example/',
          name: 'Ech0 Pro',
          logoUrl: '/files/sys-logo/content',
          version: 'v2.0.0',
          locale: 'zh-CN',
        }),
      ),
    )
    vi.stubGlobal('fetch', fetchMock)

    const info = await fetchPeerProfile('https://pro.example/')
    expect(info).toMatchObject({
      server_name: 'Ech0 Pro',
      server_url: 'https://pro.example',
      logo: 'https://pro.example/files/sys-logo/content',
      protocol: CONNECT_PROTOCOL_V1,
      endpoint_id: 'ep_1',
    })
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(fetchMock.mock.calls[0]?.[0]).toBe('https://pro.example/api/v1/connect/profile')
    expect(fetchMock.mock.calls[0]?.[1]).toMatchObject({ credentials: 'omit' })
  })

  it('falls back to legacy /api/connect on 404 or SPA HTML 200', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(mockResponse(404, ''))
      .mockResolvedValueOnce(
        mockResponse(
          200,
          JSON.stringify({
            code: 1,
            data: {
              server_name: 'Old OSS',
              server_url: 'https://old.example',
              logo: '/Ech0.svg',
              total_echos: 12,
              today_echos: 1,
              sys_username: 'admin',
              version: 'v1.4.0',
            },
          }),
        ),
      )
    vi.stubGlobal('fetch', fetchMock)

    const info = await fetchPeerProfile('https://old.example')
    expect(info).toMatchObject({
      server_name: 'Old OSS',
      protocol: CONNECT_PROTOCOL_LEGACY,
    })
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('refuses to downgrade when v1 profile url mismatches base', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      mockResponse(
        200,
        JSON.stringify({
          protocol: CONNECT_PROTOCOL_V1,
          endpointId: 'ep_evil',
          url: 'https://other.example',
          name: 'Spoofed',
        }),
      ),
    )
    vi.stubGlobal('fetch', fetchMock)

    const info = await fetchPeerProfile('https://pro.example')
    expect(info).toBeNull()
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('fetches and maps v1 echoes with tags, attachments, and nextPageToken', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      mockResponse(
        200,
        JSON.stringify({
          echoes: [
            {
              id: '01900000-0000-7000-8000-000000000002',
              authorUsername: 'alice',
              content: 'hello from pro',
              layout: 'grid',
              visibility: 'public',
              tags: [{ id: 't1', label: 'design' }],
              attachments: [
                {
                  position: 0,
                  file: {
                    id: 'file_1',
                    label: 'pic.png',
                    mimeType: 'image/png',
                    sizeBytes: 1234,
                  },
                },
              ],
              createTime: '2026-12-27T12:00:00Z',
            },
            {
              id: '01900000-0000-7000-8000-000000000001',
              visibility: 'private',
              content: 'must be dropped',
            },
          ],
          nextPageToken: 'cursor-2',
        }),
      ),
    )
    vi.stubGlobal('fetch', fetchMock)

    const page = await fetchPeerEchoesPage({
      baseUrl: 'https://pro.example',
      protocol: CONNECT_PROTOCOL_V1,
      page: 1,
      pageSize: 10,
      pageToken: '',
      info: {
        server_name: 'Ech0 Pro',
        server_url: 'https://pro.example',
        logo: 'https://pro.example/logo.svg',
        total_echos: 0,
        today_echos: 0,
        sys_username: '',
        version: 'v2.0.0',
      },
    })

    expect(page.items).toHaveLength(1)
    expect(page.items[0]?.protocol).toBe(CONNECT_PROTOCOL_V1)
    expect(page.nextPageToken).toBe('cursor-2')
    expect(page.hasMore).toBe(true)
    expect(page.items[0]?.tags?.[0]?.name).toBe('design')
    expect(page.items[0]?.echo_files?.[0]?.file?.url).toBe(
      'https://pro.example/files/file_1/content',
    )
    expect(fetchMock.mock.calls[0]?.[0]).toBe(
      'https://pro.example/api/v1/echoes?visibility=public&page_size=10',
    )
  })

  it('drops unsafe logo urls and resolves root-relative paths', () => {
    expect(sanitizePeerLogoUrl('/logo.png', 'https://pro.example')).toBe(
      'https://pro.example/logo.png',
    )
    expect(sanitizePeerLogoUrl('javascript:alert(1)', 'https://pro.example')).toBe(
      'https://pro.example/Ech0.svg',
    )
    expect(sanitizePeerLogoUrl('https://user:pass@evil.example/a.png', 'https://pro.example')).toBe(
      'https://pro.example/Ech0.svg',
    )
    expect(mapV1EchoToHubEcho({ id: 'x', visibility: 'protected' }, 'https://pro.example')).toBeNull()
  })

  it('pairs Live Photo still and motion clip even when clip appears first', () => {
    const mapped = mapV1EchoToHubEcho(
      {
        id: 'echo-live-pair',
        visibility: 'public',
        attachments: [
          {
            position: 0,
            file: {
              id: 'clip-1',
              mimeType: 'video/quicktime',
              meta: { video: { motion: { family: 'pair', role: 'video', groupId: 'g-1' } } },
            },
          },
          {
            position: 1,
            file: {
              id: 'still-1',
              mimeType: 'image/jpeg',
              meta: { image: { width: 1200, height: 900, motion: { family: 'pair', role: 'still', groupId: 'g-1' } } },
            },
          },
        ],
      },
      'https://pro.example',
    )

    expect(mapped?.echo_files).toHaveLength(1)
    expect(mapped?.echo_files?.[0]?.file).toMatchObject({
      id: 'still-1',
      url: 'https://pro.example/files/still-1/content',
      live_photo: true,
      live_video_url: 'https://pro.example/files/clip-1/content',
    })
  })

  it('maps single embedded Motion Photo to ?motion=true', () => {
    const mapped = mapV1EchoToHubEcho(
      {
        id: 'echo-live-single',
        visibility: 'public',
        attachments: [
          {
            position: 0,
            file: {
              id: 'motion-1',
              mimeType: 'image/jpeg',
              meta: { image: { motion: { family: 'single' } } },
            },
          },
        ],
      },
      'https://pro.example',
    )

    expect(mapped?.echo_files).toHaveLength(1)
    expect(mapped?.echo_files?.[0]?.file).toMatchObject({
      live_photo: true,
      live_video_url: 'https://pro.example/files/motion-1/content?motion=true',
    })
  })
})
