<script setup lang="ts">
import { watch } from "vue";
import { useRouter } from "vue-router";
import { PageDetail } from "@/components/acrux-ui/page";
import { IconBtn } from "@/components/acrux-ui/base";
import { RemovalButton, useFormModel } from "@/components/acrux-ui/actions";
import {
  DataItem,
  DataView,
  DateFormatter,
  Token as TokenDisplay,
  UUID,
} from "@/components/acrux-ui/display";
import { useRouteParams } from "@vueuse/router";
import { useAsyncState, useHonoApi } from "@geektr.cloud/acrux-core";
import { Card, CardContent } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { useDnsCredentialStore } from "@/stores/dnsCredentials";
import { client } from "@/utils/api";
import { Edit } from "@lucide/vue";

const id = useRouteParams<string>("id");
const router = useRouter();
const { useRemoval } = useDnsCredentialStore();
const { update } = useFormModel(() => import("./DnsCredentialEditor.vue"));

const fetchItem = useHonoApi(() =>
  client.api["dns-credentials"][":id"].$get({ param: { id: id.value } }),
);
const [item, status, reload] = useAsyncState(fetchItem, undefined, {
  immediate: true,
});
const removal = useRemoval(id);

const providerLabel = (p: string) =>
  p === "cloudflare" ? "Cloudflare" : p === "alicloud" ? "阿里云" : p;

const onRemoved = () => {
  void router.push({ name: "dns-credentials" });
};

watch(id, () => void reload());
</script>

<template>
  <PageDetail
    :title="item?.name || 'DNS 凭据详情'"
    :back-to="{ name: 'dns-credentials' }"
    back-label="返回 DNS 凭据列表"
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
          aria-label="编辑 DNS 凭据"
          title="编辑 DNS 凭据"
          @click="update(item.id)"
        />
        <RemovalButton
          :ctx="removal"
          message="确定删除此 DNS 凭据？绑定的域名将解除关联。"
          trigger-label="删除 DNS 凭据"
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
            <DataItem label="服务商">
              <Badge variant="secondary">{{
                providerLabel(item.provider)
              }}</Badge>
            </DataItem>

            <template v-if="item.provider === 'cloudflare'">
              <DataItem label="API Token">
                <TokenDisplay
                  v-if="item.creds && 'apiToken' in item.creds"
                  :value="item.creds.apiToken"
                />
                <span v-else class="text-muted-foreground">(无)</span>
              </DataItem>
            </template>

            <template v-else-if="item.provider === 'alicloud'">
              <DataItem label="AccessKey ID">
                <TokenDisplay
                  v-if="item.creds && 'accessKeyId' in item.creds"
                  :value="item.creds.accessKeyId"
                />
                <span v-else class="text-muted-foreground">(无)</span>
              </DataItem>
              <DataItem label="AccessKey Secret">
                <TokenDisplay
                  v-if="item.creds && 'accessKeySecret' in item.creds"
                  :value="item.creds.accessKeySecret"
                />
                <span v-else class="text-muted-foreground">(无)</span>
              </DataItem>
            </template>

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
