<script setup lang="ts">
definePageMeta({
  layout: 'website',
})

useSeoMeta({
  title: 'Privacy Policy - Aghazjah',
  description: 'Publication status of the Aghazjah privacy policy.',
})
</script>

<template>
  <v-container class="py-12">
    <v-row justify="center">
      <v-col cols="12" md="8">
        <h1 class="text-h4 mb-4">Privacy Policy</h1>
        <v-alert type="warning" variant="tonal">
          The Aghazjah privacy policy is being prepared and has not been
          published yet. The upstream project's privacy policy does not
          describe this deployment and must not be relied on here.
        </v-alert>
      </v-col>
    </v-row>
  </v-container>
</template>
