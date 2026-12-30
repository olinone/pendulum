import { ComponentFixture, TestBed } from '@angular/core/testing';
import { StrataModalRef, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { Request as VaultRequest } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { ImportCurlModalComponent } from './import-curl-modal';

describe('ImportCurlModalComponent', () => {
  let fixture: ComponentFixture<ImportCurlModalComponent>;
  let component: ImportCurlModalComponent;

  it('imports a cURL command into the selected collection and closes with the request', async () => {
    const imported = new VaultRequest({ id: 'req-1', name: 'Imported', method: 'POST' });
    const mockApi = createMockPendulumApi({
      importCurl: vi.fn().mockResolvedValue(imported),
    });
    const closeSpy = vi.fn();

    await TestBed.configureTestingModule({
      imports: [ImportCurlModalComponent],
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: closeSpy } },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(ImportCurlModalComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('collections', [{ id: 'col-1', name: 'Billing' }]);
    fixture.componentRef.setInput('defaultCollectionId', 'col-1');
    fixture.detectChanges();

    component.curlCommand.set('curl -X POST https://api.example.com/items');
    await component.submit();

    expect(mockApi.importCurl).toHaveBeenCalledWith(
      'curl -X POST https://api.example.com/items',
      'col-1',
    );
    expect(closeSpy).toHaveBeenCalledWith({ request: imported });
  });

  it('displays error when ImportCurl rejects', async () => {
    const mockApi = createMockPendulumApi({
      importCurl: vi.fn().mockRejectedValue(new Error('invalid curl')),
    });

    await TestBed.configureTestingModule({
      imports: [ImportCurlModalComponent],
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: vi.fn() } },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(ImportCurlModalComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();

    component.curlCommand.set('not a curl');
    await component.submit();
    fixture.detectChanges();

    expect(component.error()).toBe('invalid curl');
    expect(fixture.nativeElement.textContent).toContain('invalid curl');
  });
});
