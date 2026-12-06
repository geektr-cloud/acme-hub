<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useAsyncState, useHonoApi } from "@geektr.cloud/acrux-core";
import { log } from "@server/core/logs";
import { client } from "@/utils/api";
import { PageEntry } from "@/components/acrux-ui/page";
import { Select } from "@/components/acrux-ui/fields";
import { DateFormatter } from "@/components/acrux-ui/display";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useRouter } from "vue-router";

const router = useRouter();
const limit = 20;

const page = ref(1);
const consumerFilter = ref<string | null>(null);
const accountFilter = ref<string | null>(null);

const fetchLogs = useHonoApi(() =>
  client.api.logs.$get({
    query: {
      page: String(page.value),
      limit: String(limit),
      ...(consumerFilter.value ? { consumerId: consumerFilter.value } : {}),
      ...(accountFilter.value ? { account: accountFilter.value } : {}),
    },
  }),
);

const [data, status, reload] = useAsyncState(() => fetchLogs(), null, {
  immediate: true,
  resetOnExecute: false,
});

watch(page, () => reload());

// 切换任一筛选都回到第 1 页。页码本身会触发 reload，避免再发一次重复请求。
watch([consumerFilter, accountFilter], () => {
  if (page.value !== 1) page.value = 1;
  else reload();
});

const totalPages = computed(() =>
  data.value ? Math.ceil(data.value.total / limit) : 0,
);

const consumerOptions = computed(() =>
  data.value ? log.consumerFacetOptions(data.value.facets) : [],
);
const accountOptions = computed(() =>
  data.value ? log.acmeAccountFacetOptions(data.value.facets) : [],
);

const toOption = (option: log.LogFacetOption) => ({
  value: option.value,
  label: option.label,
});

const consumerCell = (item: log.LogItem) => {
  const state = log.entityDisplayState(item.consumerName);
  return {
    label: log.entityFacetLabel(item.consumerId, item.consumerName),
    link: state === "deleted" ? null : `/consumers/${item.consumerId}`,
  };
};

const accountCell = (item: log.LogItem) => {
  const accountRef = log.classifyAccountRef(
    item.acmeAccountId,
    item.acmeAccountName,
  );
  if (accountRef.kind === "unknown") {
    return { label: "未知", link: null };
  }
  if (accountRef.kind === "unbound") {
    return { label: "未绑定", link: null };
  }
  return {
    label: log.entityFacetLabel(accountRef.id, item.acmeAccountName),
    link:
      accountRef.state === "deleted" ? null : `/acme-accounts/${accountRef.id}`,
  };
};

const rows = computed(() =>
  (data.value?.items ?? []).map((item) => ({
    item,
    consumer: consumerCell(item),
    account: accountCell(item),
  })),
);

const open = (link: string | null) => {
  if (link) void router.push(link);
};
</script>

<template>
  <PageEntry
    title="日志"
    description="消费者操作日志"
    :loading="status.loading"
    :error="status.error"
    :items="data?.items ?? []"
    @retry="reload"
  >
    <template #actions>
      <Select
        v-model="consumerFilter"
        :items="consumerOptions"
        :transform-fn="toOption"
        aria-label="筛选消费者"
        clearable
        clear-text="清除消费者筛选"
        placeholder="全部消费者"
        class="w-44"
      />
      <Select
        v-model="accountFilter"
        :items="accountOptions"
        :transform-fn="toOption"
        aria-label="筛选 ACME 账户"
        clearable
        clear-text="清除账户筛选"
        placeholder="全部账户"
        class="w-44"
      />
    </template>

    <div v-if="data && data.items.length > 0" class="space-y-4">
      <Table>
        <TableCaption>共 {{ data.total }} 条日志</TableCaption>
        <TableHeader>
          <TableRow>
            <TableHead class="w-[180px]">时间</TableHead>
            <TableHead>消费者</TableHead>
            <TableHead>ACME 账户</TableHead>
            <TableHead>事件</TableHead>
            <TableHead>描述</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="row in rows" :key="row.item.id">
            <TableCell class="text-muted-foreground">
              <DateFormatter :value="row.item.createdAt" format="distance" />
            </TableCell>
            <TableCell>
              <a
                v-if="row.consumer.link"
                class="cursor-pointer text-primary hover:underline"
                @click="open(row.consumer.link)"
              >
                {{ row.consumer.label }}
              </a>
              <span v-else class="text-muted-foreground">
                {{ row.consumer.label }}
              </span>
            </TableCell>
            <TableCell>
              <a
                v-if="row.account.link"
                class="cursor-pointer text-primary hover:underline"
                @click="open(row.account.link)"
              >
                {{ row.account.label }}
              </a>
              <span v-else class="text-muted-foreground">
                {{ row.account.label }}
              </span>
            </TableCell>
            <TableCell>
              <Badge variant="secondary">{{ row.item.event }}</Badge>
            </TableCell>
            <TableCell>{{ row.item.description }}</TableCell>
          </TableRow>
        </TableBody>
      </Table>

      <div v-if="totalPages > 1" class="flex items-center justify-center gap-2">
        <Button
          variant="secondary"
          size="sm"
          :disabled="page <= 1"
          @click="page--"
        >
          上一页
        </Button>
        <span class="text-sm text-muted-foreground">
          {{ page }} / {{ totalPages }}
        </span>
        <Button
          variant="secondary"
          size="sm"
          :disabled="page >= totalPages"
          @click="page++"
        >
          下一页
        </Button>
      </div>
    </div>
  </PageEntry>
</template>
