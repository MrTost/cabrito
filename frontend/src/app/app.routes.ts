import { Routes } from '@angular/router';

import { Admin } from './admin/admin';
import { ChannelDetail } from './admin/channels/channel-detail';
import { ChannelForm } from './admin/channels/channel-form';
import { ChannelList } from './admin/channels/channel-list';
import { SourceForm } from './admin/sources/source-form';
import { SourceList } from './admin/sources/source-list';

export const routes: Routes = [
  { path: '', pathMatch: 'full', redirectTo: 'admin' },
  {
    path: 'admin',
    component: Admin,
    children: [
      { path: '', pathMatch: 'full', redirectTo: 'manage' },
      {
        path: 'manage',
        loadComponent: () => import('./admin/manage/manage').then((m) => m.Manage),
        title: 'Manage · Cabrito Admin'
      },
      { path: 'channels', component: ChannelList, title: 'Channels · Cabrito Admin' },
      { path: 'channels/new', component: ChannelForm, title: 'New Channel · Cabrito Admin' },
      { path: 'channels/:channelId', component: ChannelDetail, title: 'Channel · Cabrito Admin' },
      { path: 'channels/:channelId/edit', component: ChannelForm, title: 'Edit Channel · Cabrito Admin' },
      { path: 'sources', component: SourceList, title: 'Sources · Cabrito Admin' },
      { path: 'sources/new', component: SourceForm, title: 'New Source · Cabrito Admin' },
      { path: 'sources/:sourceId/edit', component: SourceForm, title: 'Edit Source · Cabrito Admin' },
      {
        path: 'devices',
        loadComponent: () => import('./admin/devices/devices').then((m) => m.Devices),
        title: 'Devices · Cabrito Admin'
      },
      {
        path: 'tasks',
        loadComponent: () => import('./admin/tasks/tasks').then((m) => m.Tasks),
        title: 'Tasks · Cabrito Admin'
      }
    ]
  },
  { path: '**', redirectTo: 'admin' }
];
