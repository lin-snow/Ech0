import type { DeepStringify } from "../type";

const en = {
  title: "Storage",
  tabs: {
    backend: "S3 storage",
    mounts: "Mounted storage",
  },
  defaultTarget: {
    label: "Default storage",
    description:
      "Where new uploads land when no storage is named. Existing files stay where they are.",
    local: "Local storage",
    s3: "S3 storage",
    noS3: "S3 storage is not enabled, so only local storage is available.",
  },
  backend: {
    enabled: {
      label: "Enable S3 storage",
      description:
        "New uploads are stored in the configured bucket. Existing files are not affected and stay available.",
    },
    endpoint: {
      label: "Service endpoint",
      description:
        "The API address of the S3 service, including the scheme, for example https://s3.example.com.",
      placeholder: "https://s3.example.com",
    },
    region: {
      label: "Region",
      description: "The region the bucket lives in. Leave empty to use us-east-1.",
      placeholder: "us-east-1",
    },
    bucket: {
      label: "Bucket",
      description: "The bucket that stores uploaded files.",
    },
    accessKey: {
      label: "Access key ID",
      description: "The access key ID that identifies this storage service.",
    },
    secretKey: {
      label: "Secret access key",
      description:
        "The secret access key for authentication. Stored encrypted; leave blank to keep the current key.",
      storedPlaceholder: "Stored — leave blank to keep",
      clear: "Clear stored key",
      keep: "Keep stored key",
      clearHint:
        "Saving now removes the stored secret. Enter a new key first if storage stays enabled.",
    },
    useSsl: {
      label: "Use SSL",
      description: "Reach the S3 service over an encrypted connection.",
    },
    forcePathStyle: {
      label: "Force path style",
      description:
        "Address the bucket with path-style URLs. Some S3-compatible services require this.",
    },
  },
  mounts: {
    availability:
      "This list comes from the running server; each backend shows whether it is enabled and ready.",
    empty: "No storage backend is mounted yet. Configure S3 storage to add one.",
    maxObjectSize: "Max object size: {{size}}",
    unlimited: "No limit",
    ready: "Ready",
    notReady: "Not ready",
    enabled: "Enabled",
    disabled: "Disabled",
  },
  errors: {
    endpointRequired: "Enter the S3 service endpoint.",
    endpointInvalid: "Use an absolute http:// or https:// URL.",
    bucketRequired: "Enter a bucket name.",
    accessKeyRequired: "Enter an access key.",
    secretKeyRequired: "Enter a secret key.",
  },
  saveFailed: "The instance rejected these settings. Check the highlighted fields.",
};

export type AdminStorageMessages = DeepStringify<typeof en>;

const zh: AdminStorageMessages = {
  title: "存储",
  tabs: {
    backend: "S3 存储",
    mounts: "已挂载存储",
  },
  defaultTarget: {
    label: "默认存储",
    description: "未指定存储时，新上传的文件将保存到此处。已有文件仍保留在原存储中。",
    local: "本地存储",
    s3: "S3 存储",
    noS3: "未启用 S3 存储，因此只能使用本地存储。",
  },
  backend: {
    enabled: {
      label: "启用 S3 存储",
      description: "启用后，新上传的文件将存储到指定的存储桶。已有文件不受影响，仍可正常访问。",
    },
    endpoint: {
      label: "服务端点",
      description: "S3 服务的 API 地址，需包含协议，例如 https://s3.example.com。",
      placeholder: "https://s3.example.com",
    },
    region: {
      label: "区域（Region）",
      description: "存储桶所在的区域。留空时默认使用 us-east-1。",
      placeholder: "us-east-1",
    },
    bucket: {
      label: "存储桶（Bucket）",
      description: "用于存储上传文件的存储桶名称。",
    },
    accessKey: {
      label: "访问密钥 ID",
      description: "用于验证存储服务身份的访问密钥 ID。",
    },
    secretKey: {
      label: "秘密访问密钥",
      description: "用于身份验证的秘密访问密钥。加密保存；留空则保留当前密钥。",
      storedPlaceholder: "已保存，留空即可保留",
      clear: "清除已保存的密钥",
      keep: "保留已保存的密钥",
      clearHint: "保存后将删除已保存的密钥。若继续启用存储，请先填写新密钥。",
    },
    useSsl: {
      label: "使用 SSL",
      description: "通过加密连接访问 S3 服务。",
    },
    forcePathStyle: {
      label: "强制路径样式",
      description: "使用路径式寻址访问存储桶。部分 S3 兼容服务要求启用此选项。",
    },
  },
  mounts: {
    availability: "此列表来自正在运行的服务器，每个后端会标明是否已启用以及是否就绪。",
    empty: "尚未挂载任何存储后端。配置 S3 存储即可添加。",
    maxObjectSize: "单对象上限：{{size}}",
    unlimited: "不限制",
    ready: "就绪",
    notReady: "未就绪",
    enabled: "已启用",
    disabled: "未启用",
  },
  errors: {
    endpointRequired: "请填写 S3 服务端点。",
    endpointInvalid: "请使用 http:// 或 https:// 开头的完整地址。",
    bucketRequired: "请填写存储桶名称。",
    accessKeyRequired: "请填写访问密钥 ID。",
    secretKeyRequired: "请填写秘密访问密钥。",
  },
  saveFailed: "实例拒绝了这些设置，请检查高亮的字段。",
};

export const adminStorage = { en, zh };
