<script setup lang="ts">
definePageMeta({
  layout: 'website',
  middleware: ['redirect-to-threads'],
})

useSeoMeta({
  title: 'Aghazjah SMS Gateway',
  description:
    'A self-hosted SMS gateway that uses an Android phone and its SIM card to send and receive messages through an API.',
  ogTitle: 'Aghazjah SMS Gateway',
  ogDescription:
    'Connect an Android phone to your own SMS gateway infrastructure.',
})
</script>

<template>
  <v-container class="py-16">
    <v-row justify="center">
      <v-col cols="12" md="10" lg="8" class="text-center">
        <v-chip color="primary" variant="tonal" class="mb-6">
          Aghazjah Infrastructure
        </v-chip>

        <h1 class="text-h3 text-md-h2 font-weight-bold mb-6">
          A self-hosted SMS gateway.
        </h1>

        <p class="text-h6 text-medium-emphasis mb-8">
          Connect an Android phone and its SIM card to your own server. Manage
          outgoing and incoming messages through an authenticated API and web
          dashboard.
        </p>

        <v-btn color="primary" size="large" to="/login">
          Open Aghazjah dashboard
        </v-btn>
      </v-col>
    </v-row>

    <v-row class="mt-12" justify="center">
      <v-col cols="12" md="4">
        <v-card height="100%" variant="outlined" class="pa-4">
          <v-card-title>Use your SIM</v-card-title>
          <v-card-text>
            SMS messages are sent through the SIM card in your registered
            Android phone.
          </v-card-text>
        </v-card>
      </v-col>
      <v-col cols="12" md="4">
        <v-card height="100%" variant="outlined" class="pa-4">
          <v-card-title>Control your infrastructure</v-card-title>
          <v-card-text>
            Operate the API, web dashboard and message data on infrastructure
            managed by Aghazjah.
          </v-card-text>
        </v-card>
      </v-col>
      <v-col cols="12" md="4">
        <v-card height="100%" variant="outlined" class="pa-4">
          <v-card-title>Integrate through an API</v-card-title>
          <v-card-text>
            Connect approved applications and services without exposing the
            phone or its credentials to the public.
          </v-card-text>
        </v-card>
      </v-col>
    </v-row>

    <v-row justify="center" class="mt-10">
      <v-col cols="12" md="8" class="text-center">
        <p class="text-body-medium text-medium-emphasis">
          This service is being prepared. Access and production availability
          depend on the operator's deployment and configuration.
        </p>
      </v-col>
    </v-row>
  </v-container>
</template>
