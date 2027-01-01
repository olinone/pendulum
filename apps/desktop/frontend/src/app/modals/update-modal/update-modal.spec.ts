import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { StrataModalRef, provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { UpdateCheckResult } from '../../../bindings/github.com/olinone/pendulum/apps/desktop/models';
import { PendulumApi, UpdateProgress } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { UpdateStore } from '../../core/state/update-store';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { UpdateModalComponent } from './update-modal';

describe('UpdateModalComponent', () => {
  let fixture: ComponentFixture<UpdateModalComponent>;
  let component: UpdateModalComponent;
  let updates: UpdateStore;
  let modalRefClose: ReturnType<typeof vi.fn>;
  let progressHandler: ((p: UpdateProgress) => void) | undefined;

  function setup(apiOverrides: Partial<PendulumApi> = {}) {
    modalRefClose = vi.fn();
    progressHandler = undefined;
    const mockApi = createMockPendulumApi({
      onEventWithData: vi.fn((name: string, cb: (data: unknown) => void) => {
        if (name === 'update:progress') {
          progressHandler = cb as (p: UpdateProgress) => void;
        }
        return () => {};
      }) as PendulumApi['onEventWithData'],
      ...apiOverrides,
    });

    TestBed.configureTestingModule({
      imports: [UpdateModalComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: modalRefClose } },
      ],
    });

    updates = TestBed.inject(UpdateStore);
    return mockApi;
  }

  it('installs self-update, renders progress events, and opens release notes', async () => {
    const installUpdate = vi.fn().mockResolvedValue(undefined);
    const openExternalURL = vi.fn().mockResolvedValue(undefined);
    setup({ installUpdate, openExternalURL });

    updates.result.set(
      new UpdateCheckResult({
        currentVersion: 'v0.9.3',
        latestVersion: 'v0.9.4',
        updateAvailable: true,
        canSelfUpdate: true,
        releaseUrl: 'https://github.com/olinone/pendulum/releases/tag/v0.9.4',
        downloadUrl: 'https://github.com/olinone/pendulum/releases/download/v0.9.4/Pendulum.dmg',
        message: 'Update available: v0.9.4',
      }),
    );

    fixture = TestBed.createComponent(UpdateModalComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Pendulum Update Available');
    expect(text).toContain('v0.9.3');
    expect(text).toContain('v0.9.4');

    const buttons = () =>
      Array.from(fixture.nativeElement.querySelectorAll('button')) as HTMLButtonElement[];

    buttons().find((b) => b.textContent?.includes('Release Notes'))!.click();
    expect(openExternalURL).toHaveBeenCalledWith(
      'https://github.com/olinone/pendulum/releases/tag/v0.9.4',
    );

    buttons().find((b) => b.textContent?.includes('Download & Restart'))!.click();
    fixture.detectChanges();

    expect(installUpdate).toHaveBeenCalledTimes(1);
    expect(component.updating()).toBe(true);

    progressHandler?.({
      stage: 'downloading',
      bytesDownloaded: 50,
      totalBytes: 100,
      percent: 50,
      message: 'Downloading… 50%',
    });
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('[role="progressbar"]')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('Downloading… 50%');
  });

  it('shows manual download fallback when self-update is unavailable and displays install errors', async () => {
    const installUpdate = vi.fn().mockRejectedValue(new Error('checksum mismatch'));
    const openExternalURL = vi.fn().mockResolvedValue(undefined);
    setup({ installUpdate, openExternalURL });

    updates.result.set(
      new UpdateCheckResult({
        currentVersion: 'v0.9.3',
        latestVersion: 'v0.9.4',
        updateAvailable: true,
        canSelfUpdate: false,
        selfUpdateHint: 'Self-update is only available in installed app bundles.',
        downloadUrl: 'https://github.com/olinone/pendulum/releases/download/v0.9.4/Pendulum.dmg',
        releaseUrl: 'https://github.com/olinone/pendulum/releases/tag/v0.9.4',
      }),
    );

    fixture = TestBed.createComponent(UpdateModalComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain(
      'Self-update is only available in installed app bundles.',
    );

    const downloadBtn = (
      Array.from(fixture.nativeElement.querySelectorAll('button')) as HTMLButtonElement[]
    ).find((b) => b.textContent?.includes('Download v0.9.4'))!;
    downloadBtn.click();
    expect(openExternalURL).toHaveBeenCalledWith(
      'https://github.com/olinone/pendulum/releases/download/v0.9.4/Pendulum.dmg',
    );

    await component.installUpdate();
    fixture.detectChanges();
    expect(component.updating()).toBe(false);
    expect(fixture.nativeElement.textContent).toContain('checksum mismatch');
  });
});
