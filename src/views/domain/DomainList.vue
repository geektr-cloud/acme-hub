<script setup lang="ts">
import { computed } from "vue";
import { useDomainStore } from "@/stores/domains";
import { useDnsCredentialStore } from "@/stores/dnsCredentials";
import { IconBtn } from "@/components/acrux-ui/base";
import { useConfirmPopover, useFormModel } from "@/components/acrux-ui/actions";
import { DateFormatter, UUID } from "@/components/acrux-ui/display";
import { Badge } from "@/components/ui/badge";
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

const { useAll, useRemoval } = useDomainStore();
const [items] = useAll();
const { update } = useFormModel(() => import("./DomainEditor.vue"));
const router = useRouter();

const { useAll: useAllCredentials } = useDnsCredentialStore();
const [credentials] = useAllCredentials();
const credentialName = computed(() => (id: string | null) => {
  if (!id) return null;
  return credentials.value.find((c) => c.id === id)?.name ?? "未知凭据";
});

const removal = useConfirmPopover({
  message: "确定删除该域名？",
  useRemoval,
});
</script>

<template>
  <div v-if="items.length > 0">
    <removal.ConfirmPopover />
    <Table>
      <TableCaption>共 {{ items.length }} 个域名</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead class="w-[140px]">ID</TableHead>
          <TableHead>域名</TableHead>
          <TableHead>DNS 凭据</TableHead>
          <TableHead>描述</TableHead>
          <TableHead>更新</TableHead>
          <TableHead class="w-[100px]">操作</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow
          v-for="row in items"
          :key="row.id"
          class="cursor-pointer"
          @click="router.push(`/domains/${row.id}`)"
        >
          <TableCell @click.stop>
            <UUID :value="row.id" :copy="false" />
          </TableCell>
          <TableCell class="font-mono text-sm">{{
            row.name || "(未命名)"
          }}</TableCell>
          <TableCell>
            <Badge
              v-if="credentialName(row.dnsCredentialId)"
              variant="secondary"
            >
              {{ credentialName(row.dnsCredentialId) }}
            </Badge>
            <span v-else class="text-muted-foreground">未绑定</span>
          </TableCell>
          <TableCell class="text-muted-foreground">
            {{ row.description || "(无)" }}
          </TableCell>
          <TableCell class="text-muted-foreground">
            <DateFormatter :value="row.updatedAt" format="distance" />
          </TableCell>
          <TableCell @click.stop>
            <IconBtn
              :icon="SquarePen"
              aria-label="编辑域名"
              title="编辑域名"
              @click="update(row.id)"
            />
            <IconBtn
              :icon="Trash2"
              class="text-destructive hover:text-destructive"
              aria-label="删除域名"
              title="删除域名"
              @click="(e: MouseEvent) => removal.open(e, row.id)"
            />
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
