<script setup lang="ts">
definePageMeta({
  layout: 'website',
})

useSeoMeta({
  title: 'Terms and Conditions - Aghazjah',
  description: 'Publication status of the Aghazjah service terms.',
})
</script>

<template>
  <v-container class="py-12">
    <v-row justify="center">
      <v-col cols="12" md="8">
        <h1 class="text-h4 mb-4">Terms and Conditions</h1>
        <v-alert type="warning" variant="tonal">
          The Aghazjah terms and conditions are being prepared and have not
          been published yet. Do not treat this page or the upstream project's
          terms as the terms governing this deployment.
        </v-alert>
      </v-col>
    </v-row>
  </v-container>
</template>
