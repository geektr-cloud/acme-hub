<script setup lang="ts">
import { useConsumerStore } from "@/stores/consumers";
import { useAcmeAccountStore } from "@/stores/acmeAccounts";
import { IconBtn } from "@/components/acrux-ui/base";
import { useConfirmPopover, useFormModel } from "@/components/acrux-ui/actions";
import { DateFormatter, UUID } from "@/components/acrux-ui/display";
import { Badge } from "@/components/ui/badge";
import { SquarePen, Trash2 } from "@lucide/vue";
import { computed } from "vue";
import { useRouter } from "vue-router";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

const { useAll, useRemoval } = useConsumerStore();
const [items] = useAll();
const { update } = useFormModel(() => import("./ConsumerEditor.vue"));
const router = useRouter();

const { useAll: useAllAccounts } = useAcmeAccountStore();
const [accounts] = useAllAccounts();
const accountName = computed(() => (id: string | null) => {
  if (!id) return null;
  return accounts.value.find((a) => a.id === id)?.name ?? "未知账户";
});

const removal = useConfirmPopover({
  message: "确定删除该消费者？",
  useRemoval,
});
</script>

<template>
  <div v-if="items.length > 0">
    <removal.ConfirmPopover />
    <Table>
      <TableCaption>共 {{ items.length }} 个消费者</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead class="w-[140px]">ID</TableHead>
          <TableHead>名称</TableHead>
          <TableHead>规则数</TableHead>
          <TableHead>来源 CIDR</TableHead>
          <TableHead>绑定账户</TableHead>
          <TableHead>更新</TableHead>
          <TableHead class="w-[100px]">操作</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow
          v-for="row in items"
          :key="row.id"
          class="cursor-pointer"
          @click="router.push(`/consumers/${row.id}`)"
        >
          <TableCell @click.stop>
            <UUID :value="row.id" :copy="false" />
          </TableCell>
          <TableCell>{{ row.name || "(未命名)" }}</TableCell>
          <TableCell class="text-muted-foreground">{{
            row.allow.length
          }}</TableCell>
          <TableCell class="text-muted-foreground">{{
            row.allowCidrs.length
          }}</TableCell>
          <TableCell>
            <Badge v-if="accountName(row.acmeAccountId)" variant="secondary">{{
              accountName(row.acmeAccountId)
            }}</Badge>
            <span v-else class="text-muted-foreground">未绑定</span>
          </TableCell>
          <TableCell class="text-muted-foreground">
            <DateFormatter :value="row.updatedAt" format="distance" />
          </TableCell>
          <TableCell @click.stop>
            <IconBtn
              :icon="SquarePen"
              aria-label="编辑消费者"
              title="编辑消费者"
              @click="update(row.id)"
            />
            <IconBtn
              :icon="Trash2"
              class="text-destructive hover:text-destructive"
              aria-label="删除消费者"
              title="删除消费者"
              @click="(e: MouseEvent) => removal.open(e, row.id)"
            />
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
