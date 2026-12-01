<script setup lang="ts">
import { useConsumerStore } from "@/stores/consumers";
import ConsumerList from "./ConsumerList.vue";
import { PageEntry } from "@/components/acrux-ui/page";
import { useFormModel } from "@/components/acrux-ui/actions";

const { useAll } = useConsumerStore();
const { create } = useFormModel(() => import("./ConsumerEditor.vue"));

const [items, status, refresh] = useAll();
</script>

<template>
  <PageEntry
    title="消费者（客户端）"
    description="持 token 调用本服务的消费者，限定其可申请的域名范围与来源网络"
    :loading="status.loading"
    :error="status.error"
    :items="items"
    @retry="refresh"
    @create="create"
  >
    <ConsumerList />
  </PageEntry>
</template>
