<script setup lang="ts">
import { useCertificateStore } from "@/stores/certificates";
import { IconBtn } from "@/components/acrux-ui/base";
import { useConfirmPopover } from "@/components/acrux-ui/actions";
import { DateFormatter, MultiLine, UUID } from "@/components/acrux-ui/display";
import { Trash2 } from "@lucide/vue";
import { useRouter } from "vue-router";
import { mergeCertificateDomains } from "./domains";
import { formatAbsoluteTimestamp } from "./time";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

const { useAll, useRemoval } = useCertificateStore();
const [items] = useAll();
const router = useRouter();

const removal = useConfirmPopover({
  message: "确定删除该证书？不可恢复。",
  useRemoval,
});
</script>

<template>
  <div v-if="items.length > 0">
    <removal.ConfirmPopover />
    <Table>
      <TableCaption>共 {{ items.length }} 张证书</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead class="w-[140px]">ID</TableHead>
          <TableHead class="w-[320px] min-w-[200px] text-right">域名</TableHead>
          <TableHead>最近获取</TableHead>
          <TableHead>更新</TableHead>
          <TableHead class="w-[100px]">操作</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow
          v-for="row in items"
          :key="row.id"
          class="cursor-pointer"
          @click="router.push(`/certificates/${row.id}`)"
        >
          <TableCell @click.stop>
            <UUID :value="row.id" :copy="false" />
          </TableCell>
          <TableCell class="w-[320px] min-w-[200px] whitespace-normal">
            <MultiLine
              :value="
                mergeCertificateDomains(row.commonName, row.sans).join('\n')
              "
              class="items-end text-right font-mono"
            />
          </TableCell>
          <TableCell class="text-muted-foreground">
            <DateFormatter
              v-if="row.lastFetchedAt"
              :value="row.lastFetchedAt"
              format="distance"
              :title="formatAbsoluteTimestamp(row.lastFetchedAt)"
            />
            <span v-else>从未获取</span>
          </TableCell>
          <TableCell class="text-muted-foreground">
            <DateFormatter :value="row.updatedAt" format="distance" />
          </TableCell>
          <TableCell @click.stop>
            <IconBtn
              :icon="Trash2"
              class="text-destructive hover:text-destructive"
              aria-label="删除证书"
              title="删除证书"
              @click="(e: MouseEvent) => removal.open(e, row.id)"
            />
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
