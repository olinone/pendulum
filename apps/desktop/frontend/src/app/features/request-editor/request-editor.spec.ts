import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { RequestEditorComponent } from './request-editor';

describe('RequestEditorComponent', () => {
  let fixture: ComponentFixture<RequestEditorComponent>;
  let component: RequestEditorComponent;

  beforeAll(() => {
    if (typeof globalThis.ResizeObserver === 'undefined') {
      globalThis.ResizeObserver = class ResizeObserver {
        observe(): void {}
        unobserve(): void {}
        disconnect(): void {}
      };
    }
  });

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [RequestEditorComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(RequestEditorComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('switches across all 5 request tabs', () => {
    expect(fixture.nativeElement.querySelector('app-body-tab')).toBeTruthy();

    component.activeTab.set('params');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('app-params-tab')).toBeTruthy();

    component.activeTab.set('headers');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('app-headers-tab')).toBeTruthy();

    component.activeTab.set('auth');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('app-auth-tab')).toBeTruthy();

    component.activeTab.set('options');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('app-options-tab')).toBeTruthy();
  });
});
