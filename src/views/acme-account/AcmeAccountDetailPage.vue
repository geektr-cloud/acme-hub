<script setup lang="ts">
import { computed, watch } from "vue";
import { useRouter } from "vue-router";
import { PageDetail } from "@/components/acrux-ui/page";
import { CopyBtn, IconBtn } from "@/components/acrux-ui/base";
import { Separator } from "@/components/ui/separator";
import { RemovalBtn, useFormModel } from "@/components/acrux-ui/actions";
import {
  DataItem,
  DataView,
  DateFormatter,
  Pem,
  UUID,
} from "@/components/acrux-ui/display";
import { useRouteParams } from "@vueuse/router";
import { useAsyncState, useHonoApi } from "@geektr.cloud/acrux-core";
import { Card, CardContent } from "@/components/ui/card";
import { useAcmeAccountStore } from "@/stores/acmeAccounts";
import { client } from "@/utils/api";
import { Edit } from "@lucide/vue";
import { isEab } from "./acme";

const id = useRouteParams<string>("id");
const router = useRouter();
const { useRemoval } = useAcmeAccountStore();
const { update } = useFormModel(() => import("./AcmeAccountEditor.vue"));

const fetchItem = useHonoApi(() =>
  client.api["acme-accounts"][":id"].$get({ param: { id: id.value } }),
);
const [item, status, reload] = useAsyncState(fetchItem, undefined, {
  immediate: true,
});
const removal = useRemoval(id);

const showEab = computed(() => isEab(item.value?.acmeUrl));

const onRemoved = () => {
  void router.push({ name: "acme-accounts" });
};

watch(id, () => void reload());
</script>

<template>
  <PageDetail
    :title="item?.name || 'ACME 账户详情'"
    :back-to="{ name: 'acme-accounts' }"
    back-label="返回 ACME 账户"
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
          aria-label="编辑账户"
          title="编辑账户"
          @click="update(item.id)"
        />
        <RemovalBtn
          :ctx="removal"
          message="确定删除此账户？引用它的消费者与证书会解除关联。"
          trigger-label="删除账户"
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
            <DataItem label="邮箱">{{ item.email || "(无)" }}</DataItem>
            <DataItem label="目录 URL">{{ item.acmeUrl || "(无)" }}</DataItem>
            <DataItem label="账户 URL">
              {{ item.creds?.accountUrl || "(无)" }}
              <template v-if="item.creds?.accountUrl">
                <Separator as="span" orientation="vertical" class="mx-1" />
                <CopyBtn :value="item.creds.accountUrl" />
              </template>
            </DataItem>
            <DataItem v-if="showEab" label="EAB Kid">
              <code
                v-if="item.creds?.eab?.kid"
                class="font-mono text-xs break-all"
                >{{ item.creds.eab.kid }}</code
              >
              <span v-else class="text-muted-foreground">(无)</span>
              <template v-if="item.creds?.eab?.kid">
                <Separator as="span" orientation="vertical" class="mx-1" />
                <CopyBtn :value="item.creds.eab.kid" />
              </template>
            </DataItem>
            <DataItem v-if="showEab" label="EAB HMAC Key">
              <code
                v-if="item.creds?.eab?.hmacKey"
                class="font-mono text-xs break-all"
                >{{ item.creds.eab.hmacKey }}</code
              >
              <span v-else class="text-muted-foreground">(无)</span>
              <template v-if="item.creds?.eab?.hmacKey">
                <Separator as="span" orientation="vertical" class="mx-1" />
                <CopyBtn :value="item.creds.eab.hmacKey" />
              </template>
            </DataItem>
            <DataItem label="私钥">
              <Pem
                v-if="item.creds?.privateKey"
                :value="item.creds.privateKey"
                copy
              />
              <span v-else class="text-muted-foreground">(无)</span>
            </DataItem>
            <DataItem label="公钥">
              <Pem
                v-if="item.creds?.publicKey"
                :value="item.creds.publicKey"
                copy
              />
              <span v-else class="text-muted-foreground">(无)</span>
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
    </template>
  </PageDetail>
</template>
