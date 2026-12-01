<script setup lang="ts">
import { useAcmeAccountStore } from "@/stores/acmeAccounts";
import { IconBtn } from "@/components/acrux-ui/base";
import { useConfirmPopover, useFormModel } from "@/components/acrux-ui/actions";
import { DateFormatter, UUID } from "@/components/acrux-ui/display";
import { SquarePen, Trash2 } from "@lucide/vue";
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

const { useAll, useRemoval } = useAcmeAccountStore();
const [items] = useAll();
const { update } = useFormModel(() => import("./AcmeAccountEditor.vue"));
const router = useRouter();

const removal = useConfirmPopover({
  message: "确定删除该 ACME 账户？引用它的消费者与证书会解除关联。",
  useRemoval,
});
</script>

<template>
  <div v-if="items.length > 0">
    <removal.ConfirmPopover />
    <Table>
      <TableCaption>共 {{ items.length }} 个账户</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead class="w-[140px]">ID</TableHead>
          <TableHead>名称</TableHead>
          <TableHead>邮箱</TableHead>
          <TableHead>更新</TableHead>
          <TableHead class="w-[100px]">操作</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow
          v-for="row in items"
          :key="row.id"
          class="cursor-pointer"
          @click="router.push(`/acme-accounts/${row.id}`)"
        >
          <TableCell @click.stop>
            <UUID :value="row.id" :copy="false" />
          </TableCell>
          <TableCell>{{ row.name || "(未命名)" }}</TableCell>
          <TableCell class="text-muted-foreground">{{
            row.email || "—"
          }}</TableCell>
          <TableCell class="text-muted-foreground">
            <DateFormatter :value="row.updatedAt" format="distance" />
          </TableCell>
          <TableCell @click.stop>
            <IconBtn
              :icon="SquarePen"
              aria-label="编辑账户"
              title="编辑账户"
              @click="update(row.id)"
            />
            <IconBtn
              :icon="Trash2"
              class="text-destructive hover:text-destructive"
              aria-label="删除账户"
              title="删除账户"
              @click="(e: MouseEvent) => removal.open(e, row.id)"
            />
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
