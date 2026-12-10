<script setup lang="ts">
import {
  computed,
  defineComponent,
  h,
  nextTick,
  onUnmounted,
  ref,
  watch,
} from "vue";
import { VueFinalModal, useModal } from "vue-final-modal";
import { PageDetail } from "@/components/acrux-ui/page";
import { CopyBtn, IconBtn } from "@/components/acrux-ui/base";
import { Separator } from "@/components/ui/separator";
import {
  ConfirmPopover,
  RemovalBtn,
  useFormModel,
} from "@/components/acrux-ui/actions";
import {
  CopyTag,
  DataItem,
  DataView,
  DateFormatter,
  Token as TokenDisplay,
  UUID,
} from "@/components/acrux-ui/display";
import { useRouteParams } from "@vueuse/router";
import {
  useAsyncState,
  useHonoApi,
  type Removal,
} from "@geektr.cloud/acrux-core";
import {
  Card,
  CardAction,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useConsumerStore } from "@/stores/consumers";
import { useAcmeAccountStore } from "@/stores/acmeAccounts";
import { client, rpc } from "@/utils/api";
import type { consumer } from "@server/core/consumers";
import type { pki } from "@server/core/pki";
import { formatAcmeHubDsn } from "./dsn";
import { Edit, Plus, RefreshCw, ShieldCheck } from "@lucide/vue";
import { useRouter } from "vue-router";
import { Spinner } from "@/components/ui/spinner";
import RequestCertModal from "@/views/certificate/RequestCertModal.vue";

const id = useRouteParams<string>("id");
const router = useRouter();
const { useRemoval } = useConsumerStore();
const { update } = useFormModel(() => import("./ConsumerEditor.vue"));

const fetchItem = useHonoApi(() =>
  client.api.consumers[":id"].$get({ param: { id: id.value } }),
);
const [item, status, reload] = useAsyncState(fetchItem, undefined, {
  immediate: true,
});
const removal = useRemoval(id);

// 匹配到的证书：走对外端点，用该消费者自己的 Bearer token 鉴权（同 allow 规则过滤）。
const certs = ref<pki.CertListItem[]>([]);
const certsLoading = ref(false);
const certsError = ref<string | null>(null);

async function loadCerts(token: string | undefined) {
  if (!token) {
    certs.value = [];
    return;
  }
  certsLoading.value = true;
  certsError.value = null;
  try {
    const res = await client.pki.v1.certificates.$get(
      {},
      { headers: { Authorization: `Bearer ${token}` } },
    );
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    certs.value = (await res.json()).certs;
  } catch (e) {
    certsError.value = e instanceof Error ? e.message : String(e);
    certs.value = [];
  } finally {
    certsLoading.value = false;
  }
}

watch(
  () => item.value?.token,
  (token) => void loadCerts(token),
  { immediate: true },
);

const { useAll: useAllAccounts } = useAcmeAccountStore();
const [accounts] = useAllAccounts();
const account = computed(() => {
  const aid = item.value?.acmeAccountId;
  if (!aid) return null;
  return (
    accounts.value.find((a) => a.id === aid) ?? { id: aid, name: "未知账户" }
  );
});

const ruleLabel = (type: string) => (type === "suffix" ? "后缀" : "全文");

const {
  open: openCertModal,
  close: closeCertModal,
  destroy: destroyCertModal,
} = useModal({
  component: defineComponent({
    setup(_props, { expose }) {
      const clientRef = ref(item.value);
      expose({ setClient: (c: typeof item.value) => (clientRef.value = c) });
      return () =>
        h(
          VueFinalModal,
          {
            class: "flex overflow-y-auto",
            contentClass: "m-auto",
            focusTrap: false,
            zIndexFn: ({ index }) => 50 + index,
          },
          {
            default: () =>
              h(Card, null, {
                default: () =>
                  h(CardContent, null, {
                    default: () =>
                      h(RequestCertModal, {
                        onClose: () => {
                          closeCertModal();
                          void loadCerts(item.value?.token);
                        },
                        client: clientRef.value ?? undefined,
                      }),
                  }),
              }),
          },
        );
    },
  }),
});

function onRequestCert() {
  closeCertModal();
  nextTick(() => openCertModal());
}

onUnmounted(destroyCertModal);

// DSN 只作为复制按钮的输入，不进入页面文本、store 或日志。
const copyDsn = computed(() => {
  const current = item.value;
  return current?.token ? formatAcmeHubDsn(current.id, current.token) : "";
});

const tokenActions = ref<HTMLElement>();
const rotateConfirmationOpen = ref(false);
let rotationCompletion:
  { resolve: () => void; reject: (error: unknown) => void } | undefined;

const [, rotateStatus, executeRotation] = useAsyncState(async () => {
  try {
    item.value = await rpc<consumer.Consumer>(
      client.api.consumers[":id"]["rotate-token"].$post({
        param: { id: id.value },
      }),
    );
    rotationCompletion?.resolve();
  } catch (error) {
    rotationCompletion?.reject(error);
    throw error;
  } finally {
    rotationCompletion = undefined;
  }
}, undefined);

const rotationContext: Removal<unknown> = [
  rotateStatus,
  executeRotation,
  [item, status, reload],
];

const rotateToken = () => {
  rotateConfirmationOpen.value = true;
  return new Promise<void>((resolve, reject) => {
    rotationCompletion = { resolve, reject };
  });
};

watch(rotateConfirmationOpen, (open) => {
  if (open) return;
  rotationCompletion?.resolve();
  rotationCompletion = undefined;
});

const focusRotateCancel = (event: Event) => {
  event.preventDefault();
  if (!(event.target instanceof HTMLElement)) return;
  event.target
    .querySelector<HTMLButtonElement>('button[aria-label="取消轮换"]')
    ?.focus();
};

const onRemoved = () => {
  void router.push({ name: "consumers" });
};

watch(id, () => void reload());
</script>

<template>
  <PageDetail
    :title="item?.name || '消费者详情'"
    :back-to="{ name: 'consumers' }"
    back-label="返回消费者列表"
    :loading="status.loading"
    :error="status.error"
    :empty="!status.loading && !status.error && !item"
    @retry="reload"
  >
    <template #actions>
      <template v-if="item">
        <IconBtn
          :icon="Edit"
          variant="secondary"
          aria-label="编辑消费者"
          title="编辑消费者"
          @click="update(item.id)"
        />
        <RemovalBtn
          :ctx="removal"
          message="确定删除此消费者？不可恢复。"
          trigger-label="删除消费者"
          @removed="onRemoved"
        />
      </template>
    </template>

    <template v-if="item">
      <Card>
        <CardContent>
          <DataView>
            <DataItem label="ID">
              <UUID :value="item.id" :short="0" />
            </DataItem>
            <DataItem label="名称">{{ item.name || "(未命名)" }}</DataItem>
            <DataItem label="描述">{{ item.description || "(无)" }}</DataItem>
            <DataItem label="Token">
              <template v-if="item.token">
                <span ref="tokenActions" class="inline-flex items-center gap-1">
                  <TokenDisplay :value="item.token" :on-rotate="rotateToken" />
                  <Separator as="span" orientation="vertical" class="mx-1" />
                  <CopyBtn
                    type="button"
                    :value="copyDsn"
                    label="复制 DSN"
                    aria-label="复制 DSN"
                    copied-text="已复制 DSN"
                    failed-text="复制 DSN 失败"
                  />
                </span>
                <ConfirmPopover
                  v-model:open="rotateConfirmationOpen"
                  :anchor="tokenActions"
                  :ctx="rotationContext"
                  message="确定轮换 Token？旧 Token 与旧 DSN 将立即失效。"
                  confirm-label="确认轮换"
                  cancel-label="取消轮换"
                  @open-auto-focus="focusRotateCancel"
                />
              </template>
              <span v-else class="text-muted-foreground">(无)</span>
            </DataItem>
            <DataItem label="绑定账户">
              <Badge v-if="account" variant="secondary">{{
                account.name
              }}</Badge>
              <span v-else class="text-muted-foreground">未绑定</span>
            </DataItem>
            <DataItem label="允许的域名规则">
              <div class="flex w-full flex-col gap-1">
                <div
                  v-for="(rule, i) in item.allow"
                  :key="i"
                  class="flex items-center gap-2"
                >
                  <Badge variant="outline">{{ ruleLabel(rule.type) }}</Badge>
                  <CopyTag :value="rule.pattern" variant="secondary" />
                </div>
                <span
                  v-if="item.allow.length === 0"
                  class="text-muted-foreground"
                  >无</span
                >
              </div>
            </DataItem>
            <DataItem label="来源 CIDR">
              <div class="flex w-full flex-col gap-1">
                <div
                  v-for="(cidr, i) in item.allowCidrs"
                  :key="i"
                  class="flex items-center gap-2"
                >
                  <CopyTag :value="cidr" variant="secondary" />
                </div>
                <span
                  v-if="item.allowCidrs.length === 0"
                  class="text-muted-foreground"
                  >不限（未限制来源）</span
                >
              </div>
            </DataItem>
            <DataItem label="创建时间">
              <DateFormatter :value="item.createdAt" />
            </DataItem>
            <DataItem label="更新时间">
              <DateFormatter :value="item.updatedAt" addition-distance />
            </DataItem>
          </DataView>
        </CardContent>
      </Card>

      <Card class="mt-4">
        <CardHeader>
          <CardTitle class="flex items-center gap-2 text-base">
            <ShieldCheck class="size-4" />
            证书列表
            <Badge v-if="!certsLoading" variant="secondary">{{
              certs.length
            }}</Badge>
          </CardTitle>
          <CardAction>
            <Button
              variant="secondary"
              title="申请证书"
              aria-label="申请证书"
              :disabled="!item.token"
              @click="onRequestCert()"
            >
              <Plus />
            </Button>
            <Button
              variant="secondary"
              title="刷新"
              aria-label="刷新证书列表"
              :disabled="certsLoading || !item.token"
              @click="loadCerts(item!.token)"
            >
              <RefreshCw />
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent>
          <div
            v-if="certsLoading"
            class="flex items-center gap-2 text-sm text-muted-foreground"
          >
            <Spinner class="size-4" />
            加载中…
          </div>
          <div v-else-if="certsError" class="text-sm text-destructive">
            加载失败：{{ certsError }}
          </div>
          <div v-else-if="!item.token" class="text-sm text-muted-foreground">
            消费者无 token，无法查询证书。
          </div>
          <div
            v-else-if="certs.length === 0"
            class="text-sm text-muted-foreground"
          >
            无匹配证书。
          </div>
          <div v-else class="flex flex-col gap-2">
            <div
              v-for="cert in certs"
              :key="cert.id"
              class="flex cursor-pointer flex-col gap-1.5 border p-3 transition-colors hover:bg-muted/50"
              @click="router.push(`/certificates/${cert.id}`)"
            >
              <div class="flex items-center justify-between gap-2">
                <code class="font-mono text-sm">{{ cert.commonName }}</code>
                <span class="shrink-0 text-xs text-muted-foreground">
                  <template v-if="cert.notAfter">
                    到期
                    <DateFormatter :value="cert.notAfter" format="distance" />
                  </template>
                  <span v-else>—</span>
                </span>
              </div>
              <div v-if="cert.sans.length" class="flex flex-wrap gap-1">
                <Badge
                  v-for="d in cert.sans"
                  :key="d"
                  variant="secondary"
                  class="font-mono text-xs"
                  >{{ d }}</Badge
                >
              </div>
            </div>
          </div>
        </CardContent>
      </Card>
    </template>
  </PageDetail>
</template>
