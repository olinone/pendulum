import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { InspectResult } from '../../../../../bindings/github.com/olinone/pendulum/internal/bundle/models';
import { Manifest, WorkspaceSnapshot } from '../../../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../../../core/api/pendulum-api.mock';
import { APP_ICONS } from '../../../utils/icon.config';
import { WorkspaceImportBundleFormComponent } from './workspace-import-bundle-form';

describe('WorkspaceImportBundleFormComponent', () => {
  async function setup(overrides: Partial<PendulumApi> = {}) {
    const mockApi = createMockPendulumApi(overrides);
    await TestBed.configureTestingModule({
      imports: [WorkspaceImportBundleFormComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
      ],
    }).compileComponents();

    const fixture: ComponentFixture<WorkspaceImportBundleFormComponent> = TestBed.createComponent(
      WorkspaceImportBundleFormComponent,
    );
    const component = fixture.componentInstance;
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    return { fixture, component, mockApi };
  }

  it('inspects and imports a plaintext bundle and emits snapshot', async () => {
    const snap = new WorkspaceSnapshot({
      path: '/cfg/team-api',
      manifest: new Manifest({ workspaceId: 'ws-imp', name: 'Team API', schemaVersion: 1 }),
    });
    const { component, mockApi } = await setup({
      defaultWorkspacePath: vi
        .fn()
        .mockImplementation(async (name: string) => `/cfg/${name.toLowerCase().replace(/\s+/g, '-')}`),
      pickBundleFile: vi.fn().mockResolvedValue('/tmp/team.pendulum.json'),
      inspectBundleFile: vi.fn().mockResolvedValue(
        new InspectResult({
          encrypted: false,
          workspaceName: 'Team API',
          requests: 3,
          collections: 1,
          environments: 1,
          presets: 2,
        }),
      ),
      importBundleAsWorkspace: vi.fn().mockResolvedValue(snap),
    });

    const emitted: WorkspaceSnapshot[] = [];
    component.imported.subscribe((s) => emitted.push(s));

    await component.browseBundleFile();
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(component.workspaceName()).toBe('Team API');
    expect(component.workspaceLocation()).toBe('/cfg/team-api');
    expect(component.bundleSummary(component.bundleInspect()!)).toBe(
      '3 requests · 1 collection · 1 environment · 2 presets',
    );

    component.password.set('pw123');
    component.confirmPassword.set('wrong');
    expect(component.submitDisabled()).toBe(true);

    component.confirmPassword.set('pw123');
    expect(component.submitDisabled()).toBe(false);
    await component.submit();

    expect(mockApi.importBundleAsWorkspace).toHaveBeenCalledWith(
      '/tmp/team.pendulum.json',
      '',
      'Team API',
      '/cfg/team-api',
      'pw123',
    );
    expect(emitted).toEqual([snap]);
  });

  it('requires a passphrase for encrypted bundles', async () => {
    const snap = new WorkspaceSnapshot({
      path: '/cfg/secret-api',
      manifest: new Manifest({ workspaceId: 'ws-enc', name: 'Secret API', schemaVersion: 1 }),
    });
    const { component, mockApi } = await setup({
      defaultWorkspacePath: vi.fn().mockResolvedValue('/cfg/secret-api'),
      pickBundleFile: vi.fn().mockResolvedValue('/tmp/secret.pendulum.enc.json'),
      inspectBundleFile: vi.fn().mockResolvedValue(new InspectResult({ encrypted: true })),
      importBundleAsWorkspace: vi.fn().mockResolvedValue(snap),
    });

    await component.browseBundleFile();
    component.workspaceName.set('Secret API');
    component.password.set('pw123');
    component.confirmPassword.set('pw123');
    expect(component.submitDisabled()).toBe(true);

    component.bundlePassphrase.set('bundle-secret');
    expect(component.submitDisabled()).toBe(false);
    await component.submit();

    expect(mockApi.importBundleAsWorkspace).toHaveBeenCalledWith(
      '/tmp/secret.pendulum.enc.json',
      'bundle-secret',
      'Secret API',
      '/cfg/secret-api',
      'pw123',
    );
  });
});
