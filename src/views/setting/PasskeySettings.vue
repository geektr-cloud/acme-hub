<script setup lang="ts">
import { computed, ref } from "vue";
import { useRouter } from "vue-router";
import {
  useAsyncState,
  useHonoApi,
  type UseRemoval,
} from "@geektr.cloud/acrux-core";
import { useConfirmPopover } from "@/components/acrux-ui/actions";
import { Text } from "@/components/acrux-ui/base";
import { Notice } from "@/components/acrux-ui/display";
import PasskeyCredentialItem from "@/components/passkey/PasskeyCredentialItem.vue";
import type { PasskeyCredential } from "@/components/passkey/types";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { useAuthStore } from "@/stores/auth";
import { client } from "@/utils/api";
import PubKeyEnrollment from "@/views/auth/PubKeyEnrollment.vue";

const LAST_PASSKEY_WARNING =
  "这是最后一把 Passkey。删除后将无法使用 Passkey 重新登录；当前会话会保留，退出后必须通过 PGP 授权重新登记。";

const auth = useAuthStore();
const router = useRouter();
const fetchPasskeys = useHonoApi(() => client.api.settings.passkeys.$get());
const deletePasskey = useHonoApi((id: string) =>
  client.api.settings.passkeys[":id"].$delete({ param: { id } }),
);
const updatePasskeyName = useHonoApi((id: string, name: string) =>
  client.api.settings.passkeys[":id"].$patch({
    param: { id },
    json: { name },
  }),
);

const [data, listStatus, reloadPasskeys] = useAsyncState(fetchPasskeys, null, {
  immediate: true,
});
const items = computed(() => data.value?.items ?? []);
const errorText = (caught: unknown): string =>
  caught instanceof Error ? caught.message : String(caught);
const loadError = computed(() => errorText(listStatus.error));

const adding = ref(false);
const reconciling = ref(false);
const enrollmentNameFailure = ref<{ id: string; message: string } | null>(null);
const editingId = ref<string | null>(null);
const nameDraft = ref("");
const renaming = ref(false);
const renameError = ref<string | null>(null);

const refreshAfterMutation = async () => {
  await Promise.all([reloadPasskeys(), auth.refreshPasskeyStatus()]);
};

const usePasskeyRemoval: UseRemoval<PasskeyCredential> = (id) => {
  const item = computed(() =>
    items.value.find((candidate) => candidate.id === id.value),
  );
  const [, removeStatus, remove] = useAsyncState(async () => {
    if (!id.value) throw new Error("未选择要删除的 Passkey");
    await deletePasskey(id.value);
  }, undefined);

  return [removeStatus, remove, [item, listStatus, reloadPasskeys]];
};

const removal = useConfirmPopover<PasskeyCredential>({
  message: () =>
    items.value.length === 1
      ? LAST_PASSKEY_WARNING
      : "确定删除此 Passkey？删除后，使用该凭据的认证器将无法登录。",
  useRemoval: usePasskeyRemoval,
  onRemoved: refreshAfterMutation,
});

const handleEnrolled = async ({ id, name }: { id: string; name: string }) => {
  adding.value = false;
  enrollmentNameFailure.value = null;
  if (name) {
    try {
      await updatePasskeyName(id, name);
    } catch (caught) {
      enrollmentNameFailure.value = { id, message: errorText(caught) };
    }
  }
  await refreshAfterMutation();
};

const startRename = (item: PasskeyCredential) => {
  if (renaming.value) return;
  editingId.value = item.id;
  nameDraft.value = item.name ?? "";
  renameError.value = null;
};

const cancelRename = () => {
  if (renaming.value) return;
  editingId.value = null;
  nameDraft.value = "";
  renameError.value = null;
};

const saveRename = async (id: string) => {
  if (renaming.value || editingId.value !== id) return;
  renaming.value = true;
  renameError.value = null;
  try {
    await updatePasskeyName(id, nameDraft.value.trim());
  } catch (caught) {
    renameError.value = errorText(caught);
    return;
  } finally {
    renaming.value = false;
  }

  editingId.value = null;
  nameDraft.value = "";
  if (enrollmentNameFailure.value?.id === id) {
    enrollmentNameFailure.value = null;
  }
  await reloadPasskeys();
};

const handleReconcile = async () => {
  if (reconciling.value) return;
  reconciling.value = true;
  try {
    // 网络结果未知时只核对列表；保留授权组件中的凭据、消息和签名。
    await reloadPasskeys();
  } finally {
    reconciling.value = false;
  }
};

const handleSessionCheck = async (
  complete: (authenticated: boolean) => void,
) => {
  const next = router.currentRoute.value.fullPath;
  await auth.restoreSession();
  const authenticated = auth.authenticated;
  complete(authenticated);
  if (!authenticated) {
    await router.replace({ path: "/login", query: { next } });
  }
};
</script>

<template>
  <section class="grid gap-4" aria-labelledby="passkey-settings-title">
    <removal.ConfirmPopover />

    <header class="flex flex-wrap items-start justify-between gap-3">
      <div class="grid min-w-0 gap-1">
        <Text id="passkey-settings-title" variant="section">Passkey 管理</Text>
        <Text variant="muted">
          管理可用于管理员登录的凭据。添加凭据必须通过受信 PGP 私钥授权。
        </Text>
      </div>
      <div class="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="secondary"
          :disabled="listStatus.loading"
          @click="reloadPasskeys"
        >
          {{ listStatus.loading ? "刷新中…" : "刷新列表" }}
        </Button>
        <Button
          type="button"
          aria-controls="passkey-enrollment"
          :aria-expanded="adding"
          :disabled="adding"
          @click="adding = true"
        >
          添加 Passkey
        </Button>
      </div>
    </header>

    <div
      v-if="listStatus.loading"
      class="flex items-center gap-2 text-xs text-muted-foreground"
      role="status"
    >
      <Spinner />
      正在加载 Passkey 列表…
    </div>

    <Notice v-if="listStatus.error" tone="error" title="Passkey 列表加载失败">
      {{ loadError }}
      <template #actions>
        <Button type="button" variant="secondary" @click="reloadPasskeys">
          重试
        </Button>
      </template>
    </Notice>

    <Notice
      v-if="enrollmentNameFailure"
      tone="warning"
      title="Passkey已登记，名称未保存"
    >
      凭据已添加但名称未保存，可在列表中重命名，无需重新创建。
      <span v-if="enrollmentNameFailure.message" class="block">
        {{ enrollmentNameFailure.message }}
      </span>
    </Notice>

    <Notice v-if="renameError" tone="error" title="名称保存失败">
      {{ renameError }} 可修正后重试，或清空名称后保存。
    </Notice>

    <Notice
      v-if="!listStatus.loading && !listStatus.error && items.length === 0"
      tone="warning"
      title="尚未登记 Passkey"
    >
      当前会话仍然有效；退出后必须通过 PGP 授权重新登记，才能再次使用 Passkey
      登录。
    </Notice>

    <ul
      v-if="items.length > 0"
      role="list"
      class="divide-y divide-border border-y border-border"
    >
      <li v-for="item in items" :key="item.id" class="min-w-0">
        <PasskeyCredentialItem
          :item="item"
          :editing="editingId === item.id"
          :name-draft="nameDraft"
          :saving="renaming"
          @update:name-draft="nameDraft = $event"
          @start-rename="startRename(item)"
          @cancel-rename="cancelRename"
          @save-rename="saveRename(item.id)"
          @remove="(event: MouseEvent) => removal.open(event, item.id)"
        />
      </li>
    </ul>

    <div v-if="adding" id="passkey-enrollment" class="min-w-0">
      <PubKeyEnrollment
        variant="inline"
        show-name
        title="添加 Passkey"
        description="创建新的管理员 Passkey，并使用受信任的 PGP 私钥签名授权。私钥不会离开本机，服务端确认后才会添加凭据。"
        :reconciling="reconciling"
        @enrolled="handleEnrolled"
        @reconcile="handleReconcile"
        @session-check="handleSessionCheck"
        @cancel="adding = false"
      />
    </div>
  </section>
</template>
