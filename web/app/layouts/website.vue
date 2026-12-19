<script setup lang="ts">
import { useDisplay } from 'vuetify'

const { lgAndUp } = useDisplay()
const authStore = useAuthStore()
const appStore = useAppStore()
</script>

<template>
  <v-app>
    <v-app-bar color="#121212" elevation="0">
      <v-container>
        <v-row align="center">
          <v-col class="d-flex align-center">
            <NuxtLink to="/" class="text-decoration-none text-white">
              <h2 class="mb-0">{{ appStore.appData.name }}</h2>
            </NuxtLink>
            <v-spacer />
            <v-btn
              v-if="authStore.authStateChanged && authStore.authUser !== null"
              color="primary"
              variant="flat"
              :to="{ name: 'threads' }"
            >
              Dashboard
            </v-btn>
            <v-btn
              v-else-if="authStore.authStateChanged"
              color="primary"
              variant="flat"
              :size="lgAndUp ? 'large' : 'default'"
              :to="{ name: 'login' }"
            >
              Sign in
            </v-btn>
          </v-col>
        </v-row>
      </v-container>
    </v-app-bar>

    <v-main>
      <AppToast />
      <slot />
    </v-main>

    <v-footer>
      <v-container>
        <v-row align="center">
          <v-col cols="12" md="8">
            <strong>{{ appStore.appData.name }}</strong>
            <div class="text-body-small text-medium-emphasis">
              Self-hosted SMS gateway operated by Aghazjah.
            </div>
          </v-col>
          <v-col cols="12" md="4" class="text-md-end">
            <a
              :href="appStore.appData.githubUrl"
              class="text-medium-emphasis text-decoration-none"
              target="_blank"
              rel="noopener noreferrer"
            >
              Source code
            </a>
          </v-col>
        </v-row>
      </v-container>
    </v-footer>
  </v-app>
</template>
