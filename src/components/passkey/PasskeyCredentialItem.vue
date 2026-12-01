<script setup lang="ts">
import type { ComponentPublicInstance } from "vue";
import { computed, nextTick, ref, useId, watch, useTemplateRef } from "vue";
import { Eye, KeyRound } from "@lucide/vue";
import { CopyBtn, Icon, IconBtn } from "@/components/acrux-ui/base";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { PasskeyCredential } from "./types";

const props = withDefaults(
  defineProps<{
    item: PasskeyCredential;
    editing?: boolean;
    nameDraft?: string;
    saving?: boolean;
  }>(),
  {
    editing: false,
    nameDraft: "",
    saving: false,
  },
);

const emit = defineEmits<{
  "update:nameDraft": [value: string];
  startRename: [];
  cancelRename: [];
  saveRename: [];
  remove: [event: MouseEvent];
}>();

const UNRECORDED = "未记录";
const ZERO_AAGUID = "00000000-0000-0000-0000-000000000000";
const expanded = ref(false);
const iconFailed = ref(false);
const detailsId = `passkey-details-${useId()}`;
const nameId = `passkey-name-${useId()}`;
const nameDescriptionId = `${nameId}-description`;
const nameInput = useTemplateRef<ComponentPublicInstance>("nameInput");

const normalizedName = computed(() => props.item.name?.trim() ?? "");
const providerName = computed(() => props.item.provider?.name.trim() ?? "");
const displayName = computed(
  () => normalizedName.value || providerName.value || "未命名 Passkey",
);
const shortId = computed(() => {
  const id = props.item.id;
  if (!id) return UNRECORDED;
  return id.length > 24 ? `${id.slice(0, 12)}…${id.slice(-8)}` : id;
});
const createdAtText = computed(() => {
  if (!props.item.createdAt) return UNRECORDED;
  const date = new Date(props.item.createdAt);
  if (Number.isNaN(date.getTime())) return UNRECORDED;
  return new Intl.DateTimeFormat("zh-CN", {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(date);
});

const dataIcon = (value: string | null | undefined): string | undefined => {
  if (!value || !/^data:image\/[a-z0-9.+-]+(?:;[^,]*)?,/i.test(value)) {
    return undefined;
  }
  return value;
};
const providerIcon = computed(() => dataIcon(props.item.provider?.icon));
const providerIconDark = computed(() =>
  dataIcon(props.item.provider?.icon_dark),
);
watch([providerIcon, providerIconDark], () => {
  iconFailed.value = false;
});

const backupEligibleText = (value: boolean | undefined): string => {
  if (value === true) return "可备份";
  if (value === false) return "不可备份";
  return "未知（未记录）";
};
const backedUpText = (value: boolean | undefined): string => {
  if (value === true) return "已备份";
  if (value === false) return "未备份";
  return "未知（未记录）";
};
const backupEligibleDetail = (value: boolean | undefined): string =>
  value === undefined
    ? backupEligibleText(value)
    : `${backupEligibleText(value)}（${value}）`;
const backedUpDetail = (value: boolean | undefined): string =>
  value === undefined
    ? backedUpText(value)
    : `${backedUpText(value)}（${value}）`;
const deviceTypeText = (value: string | undefined): string => {
  if (!value) return UNRECORDED;
  if (value === "single_device" || value === "singleDevice") {
    return "单设备凭据";
  }
  if (value === "multi_device" || value === "multiDevice") {
    return "多设备凭据";
  }
  return `未知（${value}）`;
};
const deviceTypeDetail = (value: string | undefined): string => {
  if (!value) return UNRECORDED;
  const label = deviceTypeText(value);
  return label.startsWith("未知") ? label : `${label}（${value}）`;
};
const aaguidText = (value: string | undefined): string => {
  if (!value) return UNRECORDED;
  return value.toLowerCase() === ZERO_AAGUID ? `未知（${value}）` : value;
};
const counterText = (value: number | undefined): string =>
  typeof value === "number" && Number.isFinite(value)
    ? String(value)
    : UNRECORDED;
const transportsText = (value: string[] | undefined): string => {
  if (value === undefined) return UNRECORDED;
  return value.length ? value.join("、") : "[]";
};

const details = computed(() => {
  const metadata = props.item.metadata;
  return [
    {
      key: "id",
      label: "Credential ID",
      value: props.item.id || UNRECORDED,
      copyValue: props.item.id || undefined,
      copyLabel: "复制 Credential ID",
      monospace: true,
    },
    {
      key: "public-key",
      label: "公钥",
      value: props.item.public_key || UNRECORDED,
      copyValue: props.item.public_key || undefined,
      copyLabel: "复制公钥",
      monospace: true,
    },
    {
      key: "name",
      label: "名称",
      value: props.item.name || UNRECORDED,
    },
    {
      key: "aaguid",
      label: "AAGUID",
      value: aaguidText(metadata?.aaguid),
      monospace: true,
    },
    { key: "fmt", label: "fmt", value: metadata?.fmt || UNRECORDED },
    {
      key: "counter",
      label: "counter",
      value: counterText(metadata?.counter),
      monospace: true,
    },
    {
      key: "transports",
      label: "transports",
      value: transportsText(metadata?.transports),
    },
    {
      key: "backup-eligible",
      label: "BE（Backup Eligible）",
      value: backupEligibleDetail(metadata?.backup_eligible),
    },
    {
      key: "backed-up",
      label: "BS（Backup State）",
      value: backedUpDetail(metadata?.backed_up),
    },
    {
      key: "device-type",
      label: "device_type",
      value: deviceTypeDetail(metadata?.device_type),
    },
    {
      key: "created-at",
      label: "createdAt",
      value: props.item.createdAt || UNRECORDED,
      monospace: true,
    },
    {
      key: "provider",
      label: "provider",
      value: providerName.value || UNRECORDED,
    },
  ];
});

watch(
  () => props.editing,
  async (editing) => {
    if (!editing) return;
    await nextTick();
    const element = nameInput.value?.$el;
    if (element instanceof HTMLInputElement) {
      element.focus();
      element.select();
    }
  },
);
</script>

<template>
  <div class="grid min-w-0 gap-3 py-3">
    <div class="flex min-w-0 flex-col gap-3 sm:flex-row sm:items-start">
      <div class="flex min-w-0 flex-1 items-start gap-3">
        <span
          class="flex size-8 shrink-0 items-center justify-center border border-border bg-muted text-muted-foreground"
        >
          <picture
            v-if="!iconFailed && (providerIcon || providerIconDark)"
            class="flex items-center justify-center"
          >
            <source
              v-if="providerIcon && providerIconDark"
              media="(prefers-color-scheme: dark)"
              :srcset="providerIconDark"
            />
            <img
              :src="providerIcon || providerIconDark"
              alt=""
              width="20"
              height="20"
              class="size-5 object-contain"
              @error="iconFailed = true"
            />
          </picture>
          <Icon v-else :icon="KeyRound" class="size-5" />
        </span>

        <div v-if="!editing" class="grid min-w-0 flex-1 gap-1.5">
          <div class="min-w-0">
            <p class="truncate text-sm font-medium text-foreground">
              {{ displayName }}
            </p>
            <p
              v-if="normalizedName && providerName"
              class="truncate text-xs text-muted-foreground"
            >
              {{ providerName }}
            </p>
            <p v-else-if="!providerName" class="text-xs text-muted-foreground">
              厂商 / 型号未记录
            </p>
          </div>
          <div
            class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground"
          >
            <code class="break-all">{{ shortId }}</code>
            <CopyBtn
              v-if="item.id"
              :value="item.id"
              label="复制 Credential ID"
            />
            <span aria-hidden="true">·</span>
            <span>创建于 {{ createdAtText }}</span>
          </div>
          <div class="flex flex-wrap gap-x-3 gap-y-1 text-xs">
            <span
              >BE：{{
                backupEligibleText(item.metadata?.backup_eligible)
              }}</span
            >
            <span>BS：{{ backedUpText(item.metadata?.backed_up) }}</span>
            <span>{{ deviceTypeText(item.metadata?.device_type) }}</span>
          </div>
        </div>

        <form
          v-else
          class="grid min-w-0 flex-1 gap-2"
          :aria-label="`重命名 ${displayName}`"
          @submit.prevent="emit('saveRename')"
        >
          <label :for="nameId" class="text-xs font-medium">Passkey 名称</label>
          <p :id="nameDescriptionId" class="text-xs text-muted-foreground">
            可选，最多 100 个字符；留空保存可清除名称。
          </p>
          <Input
            :id="nameId"
            ref="nameInput"
            :model-value="nameDraft"
            name="passkey_name"
            maxlength="100"
            :disabled="saving"
            :aria-describedby="nameDescriptionId"
            @update:model-value="emit('update:nameDraft', String($event))"
          />
          <div class="flex flex-wrap gap-2">
            <Button type="submit" size="sm" :disabled="saving">
              {{ saving ? "保存中…" : "保存" }}
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              :disabled="saving"
              @click="emit('cancelRename')"
            >
              取消
            </Button>
          </div>
        </form>
      </div>

      <div class="flex shrink-0 flex-wrap items-center gap-1">
        <IconBtn
          :icon="Eye"
          size="icon-sm"
          :aria-expanded="expanded"
          :aria-controls="detailsId"
          :aria-label="`${expanded ? '收起' : '展开'} ${displayName} 的完整信息`"
          @click="expanded = !expanded"
        />
        <Button
          v-if="!editing"
          type="button"
          size="sm"
          variant="secondary"
          @click="emit('startRename')"
        >
          重命名
        </Button>
        <Button
          type="button"
          size="sm"
          variant="destructive"
          :aria-label="`删除 ${displayName}`"
          @click="(event: MouseEvent) => emit('remove', event)"
        >
          删除
        </Button>
      </div>
    </div>

    <div
      v-show="expanded"
      :id="detailsId"
      class="grid min-w-0 gap-3 border border-border bg-muted/30 p-3"
    >
      <p class="text-xs text-muted-foreground">
        BE = Backup Eligible（可备份资格），BS = Backup
        State（备份状态）。这些值是登记时的快照，不代表认证器当前状态。
      </p>
      <dl class="grid min-w-0 gap-3 text-xs">
        <div
          v-for="detail in details"
          :key="detail.key"
          class="grid min-w-0 gap-1 sm:grid-cols-[10rem_minmax(0,1fr)] sm:gap-3"
        >
          <dt class="flex items-center gap-1 text-muted-foreground">
            <span>{{ detail.label }}</span>
            <CopyBtn
              v-if="detail.copyValue"
              :value="detail.copyValue"
              :label="detail.copyLabel"
            />
          </dt>
          <dd class="min-w-0 break-words">
            <code
              v-if="detail.monospace"
              class="block max-w-full whitespace-pre-wrap break-all"
              >{{ detail.value }}</code
            >
            <template v-else>{{ detail.value }}</template>
          </dd>
        </div>
      </dl>
    </div>
  </div>
</template>
