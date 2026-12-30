import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { StrataModalRef, provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { ExportBundleModalComponent } from './export-bundle-modal';

describe('ExportBundleModalComponent', () => {
  beforeAll(() => {
    if (typeof globalThis.ResizeObserver === 'undefined') {
      globalThis.ResizeObserver = class ResizeObserver {
        observe(): void {}
        unobserve(): void {}
        disconnect(): void {}
      };
    }
  });

  it('exports an encrypted bundle and surfaces the generated passphrase once', async () => {
    const mockApi = createMockPendulumApi({
      exportBundle: vi.fn().mockResolvedValue({
        filename: 'billing-bundle.json',
        content: '{"encrypted":true}',
        generatedPassphrase: true,
        passphrase: 'one-time-passphrase',
      }),
      saveResponseFile: vi.fn().mockResolvedValue('/tmp/billing-bundle.json'),
    });
    const closeSpy = vi.fn();

    await TestBed.configureTestingModule({
      imports: [ExportBundleModalComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: closeSpy } },
      ],
    }).compileComponents();

    const fixture: ComponentFixture<ExportBundleModalComponent> = TestBed.createComponent(
      ExportBundleModalComponent,
    );
    const component = fixture.componentInstance;
    fixture.componentRef.setInput('collections', [{ id: 'col-1', name: 'Billing' }]);
    fixture.componentRef.setInput('defaultCollectionId', 'col-1');
    fixture.detectChanges();

    component.mode.set('encrypted');
    await component.exportToFile();
    fixture.detectChanges();

    expect(mockApi.exportBundle).toHaveBeenCalledWith('col-1', 'encrypted', '');
    expect(mockApi.saveResponseFile).toHaveBeenCalledWith(
      'billing-bundle.json',
      '{"encrypted":true}',
    );
    expect(component.savedPath()).toBe('/tmp/billing-bundle.json');
    expect(component.generatedPassphrase()).toBe('one-time-passphrase');
    expect(fixture.nativeElement.textContent).toContain('one-time-passphrase');

    component.close();
    expect(closeSpy).toHaveBeenCalledWith({ savedPath: '/tmp/billing-bundle.json' });
  });
});
