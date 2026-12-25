import { createPinia } from 'pinia';
import Antd from 'ant-design-vue';
import { createApp } from 'vue';

import 'ant-design-vue/dist/reset.css';
import './styles/index.css';

import App from './App.vue';
import { permission } from './directives/permission';
import { router } from './router';

const app = createApp(App);
app.use(createPinia());
app.use(Antd);
app.use(router);
app.directive('permission', permission);
app.mount('#app');
