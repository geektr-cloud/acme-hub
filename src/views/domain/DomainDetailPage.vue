<script setup lang="ts">
import { computed, watch } from "vue";
import { useRouter } from "vue-router";
import { PageDetail } from "@/components/acrux-ui/page";
import { IconBtn } from "@/components/acrux-ui/base";
import { RemovalButton, useFormModel } from "@/components/acrux-ui/actions";
import {
  DataItem,
  DataView,
  DateFormatter,
  UUID,
} from "@/components/acrux-ui/display";
import { useRouteParams } from "@vueuse/router";
import { useAsyncState, useHonoApi } from "@geektr.cloud/acrux-core";
import { Card, CardContent } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { useDomainStore } from "@/stores/domains";
import { useDnsCredentialStore } from "@/stores/dnsCredentials";
import { client } from "@/utils/api";
import { Edit } from "@lucide/vue";

const id = useRouteParams<string>("id");
const router = useRouter();
const { useRemoval } = useDomainStore();
const { update } = useFormModel(() => import("./DomainEditor.vue"));

const fetchItem = useHonoApi(() =>
  client.api.domains[":id"].$get({ param: { id: id.value } }),
);
const [item, status, reload] = useAsyncState(fetchItem, undefined, {
  immediate: true,
});
const removal = useRemoval(id);

const { useAll: useAllCredentials } = useDnsCredentialStore();
const [credentials] = useAllCredentials();
const credential = computed(() => {
  const did = item.value?.dnsCredentialId;
  if (!did) return null;
  return (
    credentials.value.find((c) => c.id === did) ?? { id: did, name: "未知凭据" }
  );
});

const onRemoved = () => {
  void router.push({ name: "domains" });
};

watch(id, () => void reload());
</script>

<template>
  <PageDetail
    :title="item?.name || '域名详情'"
    :back-to="{ name: 'domains' }"
    back-label="返回域名列表"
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
          aria-label="编辑域名"
          title="编辑域名"
          @click="update(item.id)"
        />
        <RemovalButton
          :ctx="removal"
          message="确定删除此域名？"
          trigger-label="删除域名"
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
            <DataItem label="域名">
              <span class="font-mono">{{ item.name || "(未命名)" }}</span>
            </DataItem>
            <DataItem label="描述">{{ item.description || "(无)" }}</DataItem>
            <DataItem label="DNS 凭据">
              <Badge v-if="credential" variant="secondary">{{
                credential.name
              }}</Badge>
              <span v-else class="text-muted-foreground"
                >未绑定 — 暂不可用于证书签发</span
              >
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
