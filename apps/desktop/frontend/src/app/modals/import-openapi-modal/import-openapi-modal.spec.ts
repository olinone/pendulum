import { ComponentFixture, TestBed } from '@angular/core/testing';
import { StrataModalRef, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { ImportOpenAPIModalComponent } from './import-openapi-modal';

describe('ImportOpenAPIModalComponent', () => {
  beforeAll(() => {
    if (typeof globalThis.ResizeObserver === 'undefined') {
      globalThis.ResizeObserver = class ResizeObserver {
        observe(): void {}
        unobserve(): void {}
        disconnect(): void {}
      };
    }
  });

  it('defaults to paste mode when syncing a collection without defaultSource and previews diff', async () => {
    const mockApi = createMockPendulumApi({
      previewOpenAPIImport: vi.fn().mockResolvedValue({
        collectionId: 'col-1',
        collectionName: 'Billing',
        specVersion: '3.0.3',
        notModified: false,
        applied: false,
        diff: {
          added: [{ method: 'GET', path: '/items', operationId: 'listItems', reason: 'new' }],
          updated: [],
          lossyOrOrphaned: [],
        },
      }),
      applyOpenAPIImport: vi.fn().mockResolvedValue({
        collectionId: 'col-1',
        collectionName: 'Billing',
        specVersion: '3.0.3',
        notModified: false,
        applied: true,
        diff: { added: [], updated: [], lossyOrOrphaned: [] },
      }),
    });
    const closeSpy = vi.fn();

    await TestBed.configureTestingModule({
      imports: [ImportOpenAPIModalComponent],
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: closeSpy } },
      ],
    }).compileComponents();

    const fixture: ComponentFixture<ImportOpenAPIModalComponent> = TestBed.createComponent(
      ImportOpenAPIModalComponent,
    );
    const component = fixture.componentInstance;
    fixture.componentRef.setInput('collectionId', 'col-1');
    fixture.detectChanges();

    expect(component.inputMode()).toBe('paste');
    expect(component.hasActiveInput()).toBe(false);

    component.rawSpec.set('openapi: 3.0.3');
    expect(component.hasActiveInput()).toBe(true);

    await component.previewDiff();
    fixture.detectChanges();
    expect(mockApi.previewOpenAPIImport).toHaveBeenCalledWith(
      '',
      'openapi: 3.0.3',
      'col-1',
      {},
    );
    expect(fixture.nativeElement.textContent).toContain('+1 Added');
    expect(fixture.nativeElement.textContent).toContain('GET /items');

    await component.apply();
    expect(mockApi.applyOpenAPIImport).toHaveBeenCalledWith('', 'openapi: 3.0.3', 'col-1', {});
    expect(closeSpy).toHaveBeenCalledWith({ imported: true, collectionId: 'col-1' });
  });
});
