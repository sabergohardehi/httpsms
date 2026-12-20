<script setup lang="ts">
definePageMeta({
  middleware: ['auth'],
})

useSeoMeta({
  title: 'Billing - Aghazjah',
  description: 'Billing configuration for the Aghazjah SMS Gateway.',
})
</script>

<template>
  <v-container class="py-12">
    <v-row justify="center">
      <v-col cols="12" md="8">
        <h1 class="text-h4 mb-4">Billing</h1>
        <v-alert type="info" variant="tonal">
          Billing and subscriptions are not enabled for this Aghazjah
          deployment yet. No plan, price or payment provider from the upstream
          project is active here.
        </v-alert>
      </v-col>
    </v-row>
  </v-container>
</template>
